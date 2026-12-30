# Makes the 7z and ISO files of the tests out of a folder that TestWriteSource has written:
#   $env:COSMIC_SOURCE = "C:\some\new\folder"; go test ./internal/archive -run TestWriteSource
#   powershell -ExecutionPolicy Bypass -File internal/archive/testdata/make.ps1 $env:COSMIC_SOURCE
# It needs 7-Zip, and the tar and the disc images (IMAPI) that come with Windows.
param([Parameter(Mandatory)][string]$Source)
$ErrorActionPreference = 'Stop'
$here = $PSScriptRoot
$zip = "$env:ProgramFiles\7-Zip\7z.exe"
$tar = "$env:SystemRoot\System32\tar.exe"

function New-SevenZip([string]$Name, [string[]]$Options) {
    $target = "$here\$Name.7z"
    if (Test-Path $target) { Remove-Item $target }
    Push-Location $Source
    & $zip a $target '*' -mtc=off @Options | Out-Null
    Pop-Location
}
New-SevenZip 'solid' '-m0=lzma2', '-ms=on'
New-SevenZip 'single' '-m0=lzma', '-ms=off'
New-SevenZip 'blocks' '-ms=2f', '-mf=on'
New-SevenZip 'bcj2' '-m0=BCJ2', '-m1=LZMA', '-m2=LZMA:d20', '-m3=LZMA:d20', '-mb0:1', '-mb0s1:2', '-mb0s2:3'
New-SevenZip 'ppmd' '-m0=PPMd'
New-SevenZip 'copy' '-m0=Copy', '-mhc=off'
New-SevenZip 'password' '-psecret'
New-SevenZip 'hidden' '-psecret', '-mhe=on'

function Compress-Image([string]$Name) {
    $from = [IO.File]::ReadAllBytes("$Source.$Name.iso")
    $to = New-Object IO.Compression.GZipStream ([IO.File]::Create("$here\$Name.iso.gz")), ([IO.Compression.CompressionLevel]::Optimal)
    $to.Write($from, 0, $from.Length)
    $to.Close()
    Remove-Item "$Source.$Name.iso"
}
# This tar cannot write names outside ASCII, so one file is missing in these.
$plainNames = 'empty.txt', 'photos', 'program.exe', 'read me.txt'
& $tar -c -f "$Source.rock.iso" --format iso9660 --options '!joliet,rockridge=useful' -C $Source $plainNames
Compress-Image 'rock'
& $tar -c -f "$Source.joliet.iso" --format iso9660 --options 'joliet=long,!rockridge' -C $Source $plainNames
Compress-Image 'joliet'
& $tar -c -f "$Source.plain.iso" --format iso9660 --options '!joliet,!rockridge' -C $Source $plainNames
Compress-Image 'plain'

Add-Type -TypeDefinition @'
using System; using System.IO; using System.Runtime.InteropServices; using System.Runtime.InteropServices.ComTypes;
public static class Image {
    public static void Save(object from, string path, long size) {
        var stream = (IStream)from; var all = new byte[2048]; var read = Marshal.AllocHGlobal(4);
        using (var to = File.Create(path)) for (; size > 0; size -= all.Length) { stream.Read(all, all.Length, read); to.Write(all, 0, Marshal.ReadInt32(read)); }
        Marshal.FreeHGlobal(read);
    }
}
'@
function New-Disc([string]$Name, [int]$Systems, [int]$Revision) {
    $image = New-Object -ComObject IMAPI2FS.MsftFileSystemImage
    $image.FreeMediaBlocks = 0
    $image.FileSystemsToCreate = $Systems
    if ($Revision) { $image.UDFRevision = $Revision }
    $image.Root.AddTree($Source, $false)
    $result = $image.CreateResultImage()
    [Image]::Save($result.ImageStream, "$Source.$Name.iso", [long]$result.TotalBlocks * $result.BlockSize)
    Compress-Image $Name
}
New-Disc 'windows' 3 0
New-Disc 'udf102' 4 0x102
New-Disc 'udf250' 4 0x250
New-Disc 'bridge' 7 0x102
Get-ChildItem $here | Select-Object Name, Length
