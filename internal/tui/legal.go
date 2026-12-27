// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

const (
	ContactEmail = "contact@gnuluxtech.com"
	RepoURL      = "https://github.com/GNU-LuxTech/Veil"

	// LicenseFooterLine is the subtle single-line interactive notice shown on Splash and Main Menu.
	LicenseFooterLine = "Veil · Copyright (C) 2026 GNU-LuxTech · GPL-3.0-or-later · NO WARRANTY (veil --license)"
)

// WarrantyNotice returns the GPLv3 Sections 15–16 disclaimer of warranty and limitation of liability.
func WarrantyNotice() string {
	return `Veil — Ephemeral Encrypted P2P Messenger
Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

GPLv3 Section 15 — Disclaimer of Warranty:
THERE IS NO WARRANTY FOR THE PROGRAM, TO THE EXTENT PERMITTED BY APPLICABLE LAW.
EXCEPT WHEN OTHERWISE STATED IN WRITING THE COPYRIGHT HOLDERS AND/OR OTHER PARTIES
PROVIDE THE PROGRAM "AS IS" WITHOUT WARRANTY OF ANY KIND, EITHER EXPRESSED OR
IMPLIED, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY
AND FITNESS FOR A PARTICULAR PURPOSE. THE ENTIRE RISK AS TO THE QUALITY AND
PERFORMANCE OF THE PROGRAM IS WITH YOU. SHOULD THE PROGRAM PROVE DEFECTIVE, YOU
ASSUME THE COST OF ALL NECESSARY SERVICING, REPAIR OR CORRECTION.

GPLv3 Section 16 — Limitation of Liability:
IN NO EVENT UNLESS REQUIRED BY APPLICABLE LAW OR AGREED TO IN WRITING WILL ANY
COPYRIGHT HOLDER, OR ANY OTHER PARTY WHO MODIFIES AND/OR CONVEYS THE PROGRAM AS
PERMITTED ABOVE, BE LIABLE TO YOU FOR DAMAGES, INCLUDING ANY GENERAL, SPECIAL,
INCIDENTAL OR CONSEQUENTIAL DAMAGES ARISING OUT OF THE USE OR INABILITY TO USE
THE PROGRAM (INCLUDING BUT NOT LIMITED TO LOSS OF DATA OR DATA BEING RENDERED
INACCURATE OR LOSSES SUSTAINED BY YOU OR THIRD PARTIES OR A FAILURE OF THE PROGRAM
TO OPERATE WITH ANY OTHER PROGRAMS), EVEN IF SUCH HOLDER OR OTHER PARTY HAS BEEN
ADVISED OF THE POSSIBILITY OF SUCH DAMAGES.

Experimental & Unaudited Notice:
Veil is an experimental, unaudited personal project. Do not rely on it for
high-stakes threat models without an independent security audit.`
}

// LicenseFullNotice returns the complete interactive GPLv3 notice, redistribution conditions,
// warranty disclaimer, trademark note, and maintainer contact info.
func LicenseFullNotice() string {
	return `Veil — Ephemeral Encrypted P2P Messenger
Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>
Source: https://github.com/GNU-LuxTech/Veil

This program is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later
version (SPDX: GPL-3.0-or-later).

This program comes with ABSOLUTELY NO WARRANTY.

Redistribution Conditions (GPLv3 Summary):
- You may run, study, share, and modify Veil freely, including commercially.
- If you convey copies or modified versions, you must preserve copyright and
  license notices, provide corresponding source code under GPLv3 (or later),
  and state prominent notices of any changes you made.
- Official "Veil" name and logo branding are governed separately by TRADEMARK.md.
- Full license text: LICENSE.md or https://www.gnu.org/licenses/gpl-3.0.html

Contact: contact@gnuluxtech.com

------------------------------------------------------------------------
` + WarrantyNotice()
}

// LicenseChatNotice returns the concise GPLv3 & no-warranty notice printed locally by /license.
func LicenseChatNotice() string {
	return "Veil — Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>\n" +
		"License: GNU GPLv3 or later (SPDX: GPL-3.0-or-later) — https://www.gnu.org/licenses/gpl-3.0.html\n" +
		"NO WARRANTY: Provided \"AS IS\" without warranty of any kind (GPLv3 §15–16). Experimental & unaudited.\n" +
		"Redistribution: Free software; modified distributions must remain under GPLv3 with source available.\n" +
		"Run `veil --license` or `veil --warranty` (or open License from Main Menu) for full terms."
}
