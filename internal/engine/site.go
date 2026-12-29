package engine

import (
	"context"
	"net/url"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/grab"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// FindFiles looks for files on a page, and on the pages behind it. When the
// context ends, it returns what it has until then.
func (e *Engine) FindFiles(ctx context.Context, link, depth string, progress func(pages, files int)) (model.SiteFiles, error) {
	if err := checkLink(link); err != nil {
		return model.SiteFiles{}, err
	}
	access := e.accessTo(link)
	result, err := grab.Find(ctx, e.client.As(access), grab.Options{
		Link: link, Depth: depth, Progress: progress,
		// Many servers only send a picture to somebody who comes from its page.
		Found: func(file, page string) { e.Remember(file, e.from(file, page, access)) },
	})
	if err != nil {
		return result, explain(err, link, 1)
	}
	return result, nil
}

// from is how a browser would ask for a file on a page. The cookies stay with
// the websites they belong to.
func (e *Engine) from(file, page string, access *model.Access) *model.Access {
	asked := model.Access{Referrer: referrer(file, page)}
	if access != nil {
		asked.Agent, asked.Cookies = access.Agent, access.Cookies
	}
	return &asked
}

// referrer tells another website only where the page is, and not which one. An
// unprotected one learns nothing from a protected page.
func referrer(file, page string) string {
	to, err := url.Parse(file)
	from, err2 := url.Parse(page)
	if err != nil || err2 != nil || from.Scheme == "https" && to.Scheme != "https" {
		return ""
	}
	from.User, from.Fragment, from.RawFragment = nil, "", ""
	if from.Host != to.Host {
		return from.Scheme + "://" + from.Host + "/"
	}
	return from.String()
}

func isWebPage(info fetch.Info) bool { return info.ContentType == "text/html" }
