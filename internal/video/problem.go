package video

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

const signIn = "If you can watch it when you are signed in, set up your sign-in in Settings, Video sites."

// unreachable is what yt-dlp says when there is no answer at all.
var unreachable = regexp.MustCompile(`(?i)getaddrinfo|timed out|timeout|unable to connect|connection|TransportError`)

// silent can be read as a failure, and as a sign that there is no internet.
func silent(site string) error {
	return errors.Join(fetch.ErrUnreachable, failure("%s does not answer.", "Check your internet connection, then try again.", site))
}

// problems turns what yt-dlp says into words for a person. The first match wins.
var problems = []struct {
	said            *regexp.Regexp
	message, advice string
}{
	{regexp.MustCompile(`(?i)\bDRM\b`), "%s protects this video against copying.", "Cosmic cannot download it, and no update will change that."},
	{regexp.MustCompile(`(?i)not a bot|captcha`), "%s wants proof that you are not a robot.", "Wait a while. " + signIn},
	{regexp.MustCompile(`(?i)confirm your age|age.restricted|inappropriate for some`), "%s shows this video only to adults who are signed in.", signIn},
	{regexp.MustCompile(`(?i)members.only|join this channel|purchase|subscribers? only|requires payment|premium`), "%s shows this video only to people who pay for it.", signIn},
	{regexp.MustCompile(`(?i)\bprivate\b|only available for registered|not authorized|protected tweet`), "This video on %s is private.", signIn},
	{regexp.MustCompile(`(?i)in your (country|location|region)|geo.?restrict|geo.?block`), "%s does not show this video in your country.", "Cosmic cannot change that."},
	{regexp.MustCompile(`(?i)IP address is blocked`), "%s does not show this video to your internet connection.", "Try again later or from another network."},
	{regexp.MustCompile(`(?i)log.?in|sign.?in|cookies|authenticat|registered users|empty media response`), "%s shows this only to people who are signed in.", signIn},
	{regexp.MustCompile(`(?i)premieres? in|will begin|not started|upcoming`), "This video on %s has not started yet.", "Try again when it is over."},
	{regexp.MustCompile(`(?i)unsupported url|no video|no media|no formats|not a video|there.s no|does not contain`), "Cosmic found no video at this link on %s.", "Open the video itself, then copy its link."},
	{regexp.MustCompile(`(?i)HTTP Error 429|too many requests|rate.?limit`), "%s gets too many requests from you.", "Wait a while, then try again."},
	{regexp.MustCompile(`(?i)HTTP Error (404|410)|not found|removed|deleted|no longer|unavailable|does not exist|not available|terminated`), "This video is no longer on %s.", "Check the link, or look for the video somewhere else."},
	{regexp.MustCompile(`(?i)HTTP Error 403|forbidden`), "%s refused to show this video (403).", "Try again later. If it keeps happening, update the video tools in Settings, Video sites."},
}

func explain(err error, site string) error {
	var run *tools.RunError
	if errors.Is(err, context.DeadlineExceeded) {
		return silent(site)
	}
	if !errors.As(err, &run) {
		return err
	}
	said := run.Output
	// Warnings come before the error that ended it.
	if at := strings.LastIndex(said, "ERROR:"); at >= 0 {
		said = said[at:]
	}
	for _, problem := range problems {
		if problem.said.MatchString(said) {
			return failure(problem.message, problem.advice, site)
		}
	}
	if unreachable.MatchString(said) {
		return silent(site)
	}
	return failure("Cosmic could not read this page on %s.", "The site may have changed. Update the video tools in Settings, Video sites, then try again.", site)
}

func failure(message, advice, site string) *model.Failure {
	return &model.Failure{Message: strings.Replace(message, "%s", site, 1), Advice: advice}
}

// siteOf is the name of the website for a sentence.
func siteOf(link string) string {
	host := strings.TrimPrefix(hostOf(link), "www.")
	names := map[string]string{
		"youtube.com": "YouTube", "youtu.be": "YouTube", "x.com": "X", "twitter.com": "X", "instagram.com": "Instagram",
		"facebook.com": "Facebook", "fb.watch": "Facebook", "tiktok.com": "TikTok", "vimeo.com": "Vimeo", "reddit.com": "Reddit",
		"redd.it": "Reddit", "twitch.tv": "Twitch", "dailymotion.com": "Dailymotion", "soundcloud.com": "SoundCloud", "pinterest.com": "Pinterest",
	}
	for site, name := range names {
		if on(host, site) {
			return name
		}
	}
	return host
}
