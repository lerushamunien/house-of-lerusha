package main

import (
	"fmt"
	"net/smtp"
)

// sendEmail sends a plain-text email via Gmail SMTP.
//
// NOTE: the Gmail app password below is hardcoded. If this code is ever
// pushed somewhere public (GitHub, shared with anyone, etc.) that password
// is exposed in plain text. Recommended fix: move it to an environment
// variable, e.g.
//
//	password := os.Getenv("LERUSHA_EMAIL_APP_PASSWORD")
//
// and set LERUSHA_EMAIL_APP_PASSWORD in your shell/host before running the
// server, instead of hardcoding it here.
func sendEmail(to string, subject string, body string) {
	from := "lerushisonfire3@gmail.com"
	password := "oiux hwgk pdrr bhhc"

	msg := []byte("Subject: " + subject + "\r\n\r\n" + body)

	auth := smtp.PlainAuth("", from, password, "smtp.gmail.com")
	err := smtp.SendMail("smtp.gmail.com:587", auth, from, []string{to}, msg)
	if err != nil {
		fmt.Println("Error sending email to", to, ":", err)
	} else {
		fmt.Println("Email sent to", to)
	}
}