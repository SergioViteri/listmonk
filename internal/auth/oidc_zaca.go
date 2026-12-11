package auth

import (
	"fmt"
	"strings"
)

// ZacaOIDCRedirectURL returns the URL the OIDC provider sends the user back to
// after login.
//
// Zacatrus: the admin is served on its own host (listmonk.zacatrus.com, VPN
// only), not on the public app.root_url (news.zacatrus.com) that goes into the
// e-mail links and can't change. If security.oidc.redirect_url is set (config
// or LISTMONK_security__oidc__redirect_url), it's used as is: the full callback
// URL, exactly as registered in the provider. If it's empty, upstream's default
// {app.root_url}/auth/oidc, so nothing changes for whoever doesn't set it.
func ZacaOIDCRedirectURL(rootURL, redirectURL string) string {
	if u := strings.TrimSpace(redirectURL); u != "" {
		return u
	}

	return fmt.Sprintf("%s/auth/oidc", strings.TrimRight(rootURL, "/"))
}
