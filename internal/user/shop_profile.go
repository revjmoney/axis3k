package user

import "strings"

// ShopFieldMax is the longest Machines, Controller or CAMSoftware value.
const ShopFieldMax = 40

// HasShopProfile reports whether u filled in any of the shop profile.
func (u *User) HasShopProfile() bool {
	return u != nil && (u.Machines != "" || u.Controller != "" || u.CAMSoftware != "")
}

// ShopProfileMatches reports whether every word of query (case ignored)
// appears in u's handle or shop profile. An empty query matches everyone.
func (u *User) ShopProfileMatches(query string) bool {
	if u == nil {
		return false
	}
	hay := strings.ToLower(u.Handle + " " + u.Machines + " " + u.Controller + " " + u.CAMSoftware)
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}
