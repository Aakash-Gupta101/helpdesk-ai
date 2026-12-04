package main

import "github.com/Aakash-Gupta101/helpdesk-ai/internal/model"

// kbArticles returns {title, body} pairs. Demo data is returned by
// functions, not kept in package variables, so nothing global can change it.
func kbArticles() [][2]string {
	return [][2]string{
		{"Resetting your password",
			"Click \"Forgot password\" on the login page and enter your account email. We send a reset link that works for 30 minutes. " +
				"Only the newest link works: requesting a new one cancels the older links. After resetting, you are logged out on all devices."},
		{"Password reset or verification email not arriving",
			"Reset and verification emails usually arrive within 5 minutes. If yours has not arrived: check your spam, junk and promotions folders; " +
				"add no-reply@helpdesk.example to your contacts; and check that the address on your account is spelled correctly. " +
				"Work email systems sometimes hold messages from new senders, so ask your IT team to allow no-reply@helpdesk.example. " +
				"You can request at most 3 reset emails per hour. If nothing arrives after these steps, support can confirm the email address on your account."},
		{"Setting up two-factor authentication",
			"Go to Settings > Security > Two-factor authentication and scan the QR code with an authenticator app. " +
				"Save the 10 backup codes somewhere safe: each works once if you lose your phone. Support cannot turn off two-factor authentication without verifying your identity."},
		{"Changing the email address on your account",
			"Go to Settings > Profile > Email, enter the new address and confirm it from the link we send to that address. " +
				"Until you confirm, the old address stays active. If you no longer have access to the old address, contact support to verify your identity."},
		{"Refund policy",
			"Annual plans can be refunded within 14 days of the charge. Monthly plans are not refunded, but you can cancel at any time and keep access until the end of the period. " +
				"Every refund request is reviewed by the billing team. Support agents cannot approve or promise refunds; they pass the request to billing, which replies within 5 business days."},
		{"Downloading invoices",
			"Go to Settings > Billing > Invoices. Each charge has a PDF invoice you can download. " +
				"To add a company name or tax ID, update Settings > Billing > Details before the next charge; past invoices cannot be changed."},
		{"Duplicate or unexpected charges",
			"A second charge is often a temporary card authorisation, which your bank removes within 3 to 5 business days. " +
				"If both charges still show as completed after 5 business days, reply with the last 4 digits of the card and the charge dates; " +
				"the billing team checks every confirmed duplicate."},
		{"App is slow or pages do not load",
			"First check status.helpdesk.example for any ongoing incident. Then clear your browser cache, disable browser extensions, and try another browser. " +
				"If a page shows an error code such as 500, note the time and the page address and send them to support so the engineering team can check the logs."},
	}
}

func resolvedTickets() []demoTicket {
	return []demoTicket{
		{"asha@example.com", "Password reset email not received",
			"I clicked forgot password three times but no email arrives. I need to log in today.",
			model.CategoryAccount, model.PriorityHigh,
			"Sorry for the trouble. Reset emails can land in spam or promotions, so please check those folders and add no-reply@helpdesk.example to your contacts. " +
				"Your account email is correct on our side. Please request one new link; it works for 30 minutes."},
		{"ravi@example.com", "Reset link says expired",
			"The password reset link says it has expired even though I just got it.",
			model.CategoryAccount, model.PriorityMedium,
			"Only the newest reset link works, and each link is valid for 30 minutes. Please request one new link and use it straight away without requesting another."},
		{"asha@example.com", "Charged twice this month",
			"My card shows two charges for the same subscription this month.",
			model.CategoryBilling, model.PriorityHigh,
			"Thanks for flagging this. One of the charges is often a temporary authorisation that your bank removes within 3 to 5 business days. " +
				"If both are still completed after that, reply with the last 4 card digits and the dates and our billing team will check it."},
		{"ravi@example.com", "How do I download my invoice?",
			"Where can I find invoices for my company's accounts team?",
			model.CategoryBilling, model.PriorityLow,
			"You can download every invoice as a PDF from Settings > Billing > Invoices. To add your company name or tax ID, update Settings > Billing > Details before the next charge."},
		{"asha@example.com", "Dashboard very slow to load",
			"The dashboard takes almost a minute to load since yesterday.",
			model.CategoryTechnical, model.PriorityMedium,
			"There was no incident on our status page. Clearing the browser cache and disabling extensions usually fixes this; please also try another browser and let us know if it is still slow."},
		{"ravi@example.com", "Error 500 when uploading a file",
			"Uploading a PDF gives an error 500 page every time.",
			model.CategoryTechnical, model.PriorityHigh,
			"Thanks for the details. Our engineers found the cause in the logs and deployed a fix. Please try the upload again; it should work now."},
		{"asha@example.com", "How to turn on two-factor login",
			"I want to make my account more secure with a second login step.",
			model.CategoryAccount, model.PriorityLow,
			"Go to Settings > Security > Two-factor authentication and scan the QR code with an authenticator app. Please store the backup codes somewhere safe."},
		{"ravi@example.com", "Need to change my account email",
			"I am leaving my job and need to move my account to my personal email.",
			model.CategoryAccount, model.PriorityLow,
			"You can change it in Settings > Profile > Email. We send a confirmation link to the new address, and the old one stays active until you confirm."},
		{"asha@example.com", "Can I get a refund for annual plan?",
			"I bought the annual plan last week by mistake. Can I get my money back?",
			model.CategoryBilling, model.PriorityMedium,
			"Annual plans can be refunded within 14 days of the charge, and the billing team reviews each request. I have passed yours to them and they will reply within 5 business days."},
		{"ravi@example.com", "Verification email never arrived after sign up",
			"I signed up an hour ago but the verification email never came, so I cannot use my account.",
			model.CategoryAccount, model.PriorityHigh,
			"Verification emails can be held by work email filters or land in spam. Please check spam and promotions and ask your IT team to allow no-reply@helpdesk.example. " +
				"I have confirmed the address on your account is correct; please request one new email."},
	}
}
