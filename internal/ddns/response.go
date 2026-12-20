package ddns

import (
	"fmt"
	"strings"
)

// No-IP update answer codes.
const (
	CodeGood     = "good"
	CodeNoChange = "nochg"
	CodeNoHost   = "nohost"
	CodeBadAuth  = "badauth"
	CodeBadAgent = "badagent"
	CodeDonator  = "!donator"
	CodeAbuse    = "abuse"
	Code911      = "911"
)

// Response is a parsed No-IP update answer. No-IP answers one line per
// hostname; Response holds the line that matters most (any failure beats a
// success) with the address No-IP reported, if any.
type Response struct {
	Code string
	IP   string
	Raw  string
}

// severity orders answers: the worst line of a multi-host answer wins.
func severity(code string) int {
	switch code {
	case CodeGood, CodeNoChange:
		return 0
	case Code911:
		return 2
	case CodeBadAuth, CodeBadAgent, CodeAbuse, CodeNoHost, CodeDonator:
		return 3
	default:
		return 1
	}
}

// ParseResponse parses a No-IP update answer body.
func ParseResponse(body string) Response {
	var best Response
	found := false
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		r := Response{Code: strings.ToLower(fields[0]), Raw: strings.TrimSpace(line)}
		if len(fields) > 1 {
			r.IP = fields[1]
		}
		if !found || severity(r.Code) > severity(best.Code) {
			best, found = r, true
		}
	}
	if !found {
		return Response{Code: "", Raw: ""}
	}
	return best
}

// OK reports a successful update (good or nochg).
func (r Response) OK() bool {
	return r.Code == CodeGood || r.Code == CodeNoChange
}

// Fatal reports an answer No-IP's client rules say must not be retried
// automatically until the SysOp fixes something: bad credentials, an unknown
// hostname, a feature the account lacks, or a blocked client.
func (r Response) Fatal() bool {
	return severity(r.Code) == 3
}

// Err describes an unsuccessful answer, or nil for a success.
func (r Response) Err() error {
	switch r.Code {
	case CodeGood, CodeNoChange:
		return nil
	case CodeNoHost:
		return fmt.Errorf("nohost: a hostname is not in this No-IP account")
	case CodeBadAuth:
		return fmt.Errorf("badauth: No-IP rejected the username or password")
	case CodeBadAgent:
		return fmt.Errorf("badagent: No-IP blocked this update client")
	case CodeDonator:
		return fmt.Errorf("!donator: the account lacks a feature this update needs")
	case CodeAbuse:
		return fmt.Errorf("abuse: No-IP blocked updates for this hostname")
	case Code911:
		return fmt.Errorf("911: No-IP had a server problem; retrying in %d minutes", int(ServerErrorBackoff.Minutes()))
	case "":
		return fmt.Errorf("empty answer from No-IP")
	default:
		return fmt.Errorf("unexpected No-IP answer %q", truncate(r.Raw, 60))
	}
}
