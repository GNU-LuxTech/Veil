// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

const (
	GitHubSponsorsURL = "https://github.com/sponsors/GNU-LuxTech"
	MoneroAddress     = "88dQfvKnyNBi8UdirPursdFAdT4FaK37bd3WF22yqms7dFcQLniYwGD5RBiuaFgjox9WwcG2yYBHWiKrTa1BGUWgVPh9MTW"
	BitcoinAddress    = "bc1qy05n8mhz4g6pfwxjslthuxf273a63mkdnl2qk6"
	LightningAddress  = "gnuluxtech@cake.cash"
)

// SupportFullNotice returns the voluntary support overview and donation rails shown by
// `veil --support` and the Main Menu's Support Veil viewer.
func SupportFullNotice() string {
	return `Support Veil — Independent Open-Source Privacy Software
=======================================================

Veil is free and open-source forever (GNU GPLv3) — no paywalls, no ads,
no tracking, and no paid tiers.

Voluntary donations directly help fund ongoing independent development,
cross-platform builds (Linux, macOS, Android/Termux), and a future
independent third-party security audit on the road to v1.0.0.

Donation Channels:

  [1] GitHub Sponsors (0% fee on personal sponsorships):
      ` + GitHubSponsorsURL + `

  [2] Monero (XMR — private by default, zero KYC):
      ` + MoneroAddress + `

  [3] Bitcoin (BTC — Native SegWit):
      ` + BitcoinAddress + `

  [4] Bitcoin Lightning (instant coffee tips):
      ` + LightningAddress + `

In the TUI Support screen, press [1], [2], [3], or [4] to copy an address
safely (excluded from Windows Win+V & Cloud Clipboard).

Thank you for supporting independent privacy software — whether with a
coffee, a bug report, or a code review!

Contact: ` + ContactEmail
}

// SupportChatNotice returns the concise local-only notice printed by /support in chat.
func SupportChatNotice() string {
	return "Support Veil (100% voluntary — free & GPLv3 forever):\n" +
		"  GitHub Sponsors (0% fee): " + GitHubSponsorsURL + "\n" +
		"  Monero (XMR):             " + MoneroAddress + "\n" +
		"  Bitcoin (BTC):            " + BitcoinAddress + "\n" +
		"  Bitcoin Lightning:        " + LightningAddress + "\n" +
		"Donations help fund independent development & a future third-party security audit."
}
