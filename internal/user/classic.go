package user

import "time"

// ClassicData holds a caller's settings and counters for the classic
// ViSiON/2 features (AXiS/3K): their e-mail announcement, QWK cap and
// today's download tally for the daily KB limit. It lives in users.json
// under "classic".
type ClassicData struct {
	// MailAnnouncement is shown to anyone sending this caller private mail
	// (ViSiON/2 EA): up to MailAnnouncementLines lines, blank for none.
	MailAnnouncement string `json:"mailAnnouncement,omitempty"`
	// QwkMaxPerArea is the caller's own cap on messages per area in a QWK
	// packet (ViSiON/2 MG); 0 uses the board's.
	QwkMaxPerArea int `json:"qwkMaxPerArea,omitempty"`
	// DownloadDay is the local date (YYYY-MM-DD) DownloadKBToday counts.
	DownloadDay     string `json:"downloadDay,omitempty"`
	DownloadKBToday int64  `json:"downloadKBToday,omitempty"`
}

// MailAnnouncementLines is the most lines an e-mail announcement keeps.
const MailAnnouncementLines = 5

// DownloadedKBOn is the kilobytes u downloaded on day (YYYY-MM-DD), 0 when
// the tally is for another day.
func (u *User) DownloadedKBOn(day string) int64 {
	if u == nil || u.Classic.DownloadDay != day {
		return 0
	}
	return u.Classic.DownloadKBToday
}

// AddDownloadedKB adds kb to u's tally for the day at, starting a new tally
// when the day has changed.
func (u *User) AddDownloadedKB(at time.Time, kb int64) {
	if u == nil || kb <= 0 {
		return
	}
	day := at.Format("2006-01-02")
	if u.Classic.DownloadDay != day {
		u.Classic.DownloadDay = day
		u.Classic.DownloadKBToday = 0
	}
	u.Classic.DownloadKBToday += kb
}
