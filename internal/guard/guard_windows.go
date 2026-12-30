package guard

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"golang.org/x/sys/windows"
)

var (
	createInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	keepCOM        = windows.NewLazySystemDLL("ole32.dll").NewProc("CoIncrementMTAUsage")
	shell          = windows.NewLazySystemDLL("shell32.dll")
	providerHealth = windows.NewLazySystemDLL("wscapi.dll").NewProc("WscGetSecurityProviderHealth")
	trust          = windows.NewLazySystemDLL("wintrust.dll")
	proofOf        = trust.NewProc("WTHelperProvDataFromStateData")
	signerOf       = trust.NewProc("WTHelperGetProvSignerFromChain")
	certificateOf  = trust.NewProc("WTHelperGetProvCertFromChain")
)

// protection tells whether Windows knows of an antivirus that is on and up to date.
func protection() bool {
	const antivirus, good = 4, 0
	if providerHealth.Find() != nil {
		return false
	}
	health := uint32(1)
	failed, _, _ := providerHealth.Call(antivirus, uintptr(unsafe.Pointer(&health)))
	return failed == 0 && health == good
}

// Infected tells whether the antivirus keeps the file from being read.
func Infected(err error) bool {
	return errors.Is(err, windows.ERROR_VIRUS_INFECTED) || errors.Is(err, windows.ERROR_VIRUS_DELETED)
}

// stay keeps COM and the shell loaded. Otherwise Windows takes them away after
// each file, while threads of its own still run in them, and that ends Cosmic.
var stay = sync.OnceFunc(func() {
	_ = shell.Load()
	if keepCOM.Find() == nil {
		var cookie uintptr
		keepCOM.Call(uintptr(unsafe.Pointer(&cookie)))
	}
})

// onThread runs something that Windows can take long for. Nobody can end that,
// so when the time is up it goes on alone, and ok is false.
func onThread[T any](ctx context.Context, work func() T) (value T, ok bool) {
	stay()
	done := make(chan T, 1)
	go withCOM(func() { done <- work() })
	select {
	case value = <-done:
		return value, true
	case <-ctx.Done():
		return value, false
	}
}

// withCOM runs something on a thread that is ready for the parts of Windows used here.
func withCOM(work func()) {
	// COM belongs to one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const already = windows.Errno(windows.S_FALSE)
	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	switch {
	case err == nil, errors.Is(err, already):
		defer windows.CoUninitialize()
	case errors.Is(err, windows.Errno(windows.RPC_E_CHANGED_MODE)):
		// Another part of Cosmic, such as the notifications, has left this thread in
		// another mode. This one stays taken meanwhile, so Go has to find a different one.
		done := make(chan struct{})
		go func() {
			defer close(done)
			withCOM(work)
		}()
		<-done
		return
	}
	work()
}

const (
	failed  = windows.Errno(0x80004005)
	blocked = windows.Errno(0x800c000e)
)

// scan gives the file to Windows as browsers do, which asks the antivirus.
func scan(ctx context.Context, path, source string) *finding {
	err, ok := onThread(ctx, func() error { return attach(path, source) })
	if !ok {
		// Check notices the time itself.
		return nil
	}
	name := filepath.Base(path)
	switch {
	case err == nil:
		// Windows may trust the website and take the mark away.
		disk.MarkFromInternet(path)
		return nil
	case errors.Is(err, failed), Infected(err):
		return new(threat(name))
	case errors.Is(err, blocked):
		return &finding{model.Bad, 1, "Blocked by Windows", "The settings of this computer do not allow " + name + " from this website."}
	}
	return new(unreadable(name, err))
}

// attachment is the part of the interface IAttachmentExecute that is used here.
type attachment struct {
	methods *struct {
		query, addRef, release, setTitle, setClient, setPath, setName, setSource, setReferrer, checkPolicy, prompt, save uintptr
	}
}

func attach(path, source string) error {
	class := windows.GUID{Data1: 0x4125dd96, Data2: 0xe03a, Data3: 0x4103, Data4: [8]byte{0x8f, 0x70, 0xe0, 0x59, 0x7d, 0x80, 0x3b, 0x9c}}
	kind := windows.GUID{Data1: 0x73db1241, Data2: 0x1e85, Data3: 0x4581, Data4: [8]byte{0x8e, 0x4f, 0xa8, 0x1e, 0x1d, 0x0f, 0x8c, 0x57}}
	// It only tells Windows which program asks.
	cosmic := windows.GUID{Data1: 0x6c1f0b52, Data2: 0x3d5e, Data3: 0x4d0b, Data4: [8]byte{0x9a, 0x27, 0x51, 0xc0, 0x3e, 0x8d, 0x44, 0x1f}}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	var a *attachment
	const inProcess = 1
	if code, _, _ := createInstance.Call(uintptr(unsafe.Pointer(&class)), 0, inProcess, uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&a))); code != 0 {
		return codeOf(code)
	}
	defer syscall.SyscallN(a.methods.release, uintptr(unsafe.Pointer(a)))
	for _, step := range []struct {
		method uintptr
		value  unsafe.Pointer
	}{
		{a.methods.setClient, unsafe.Pointer(&cosmic)}, {a.methods.setPath, unsafe.Pointer(file)}, {a.methods.setSource, unsafe.Pointer(from)},
	} {
		if code, _, _ := syscall.SyscallN(step.method, uintptr(unsafe.Pointer(a)), uintptr(step.value)); int32(code) < 0 {
			return codeOf(code)
		}
	}
	if code, _, _ := syscall.SyscallN(a.methods.save, uintptr(unsafe.Pointer(a))); int32(code) < 0 {
		return codeOf(code)
	}
	return nil
}

// codeOf takes an error of Windows out of one of COM.
func codeOf(result uintptr) error {
	const fromWindows = 0x8007
	if uint32(result)>>16 == fromWindows {
		return windows.Errno(result & 0xffff)
	}
	return windows.Errno(uint32(result))
}

type proof struct {
	publisher string
	err       error
}

// maker tells who has signed a program, after Windows has checked the signature.
func maker(ctx context.Context, path, name string) (string, *finding) {
	found, ok := onThread(ctx, func() proof { return verify(path) })
	switch {
	case !ok:
		return "", nil
	case found.err == nil:
		return found.publisher, nil
	case errors.Is(found.err, windows.Errno(windows.TRUST_E_BAD_DIGEST)):
		return "", &finding{model.Bad, 1, "Changed program", "Somebody has changed " + name + " after its maker signed it. Cosmic does not open it. Get it from the website of the maker."}
	case errors.Is(found.err, windows.Errno(windows.CERT_E_REVOKED)), errors.Is(found.err, windows.Errno(windows.TRUST_E_EXPLICIT_DISTRUST)):
		return "", &finding{model.Bad, 1, "Withdrawn signature", "Windows no longer trusts who signed " + name + ". Cosmic does not open it."}
	}
	return "", unknownPublisher(name)
}

func verify(path string) proof {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return proof{err: err}
	}
	about := windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: file}
	data := windows.WinTrustData{
		Size: uint32(unsafe.Sizeof(windows.WinTrustData{})), UIChoice: windows.WTD_UI_NONE,
		// Whether a certificate was withdrawn is only known on the internet. This check stays on the computer.
		RevocationChecks: windows.WTD_REVOKE_NONE, ProvFlags: windows.WTD_REVOCATION_CHECK_NONE,
		UnionChoice: windows.WTD_CHOICE_FILE, StateAction: windows.WTD_STATEACTION_VERIFY,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&about),
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	found := proof{err: err}
	if err == nil {
		found.publisher = publisherIn(data.StateData)
	}
	data.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	return found
}

func publisherIn(state windows.Handle) string {
	all, _, _ := proofOf.Call(uintptr(state))
	if all == 0 {
		return ""
	}
	signer, _, _ := signerOf.Call(all, 0, 0, 0)
	if signer == 0 {
		return ""
	}
	// The first one in the chain is that of the maker.
	first, _, _ := certificateOf.Call(signer, 0)
	if first == 0 {
		return ""
	}
	certificate := (*(**struct {
		size    uint32
		context *windows.CertContext
	})(unsafe.Pointer(&first))).context
	name := make([]uint16, 256)
	windows.CertGetNameString(certificate, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, 0, nil, &name[0], uint32(len(name)))
	return windows.UTF16ToString(name)
}
