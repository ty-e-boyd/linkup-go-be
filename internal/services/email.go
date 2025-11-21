package services

import (
	"fmt"
	"log"
)

type EmailService struct {
	frontendURL string
}

func NewEmailService(frontendURL string) *EmailService {
	return &EmailService{
		frontendURL: frontendURL,
	}
}

// SendMagicLink sends a magic link email for passwordless authentication
func (e *EmailService) SendMagicLink(email, name, token string) {
	// TODO: Integrate with actual email service (SendGrid, AWS SES, etc.)
	// For now, log to console for development

	magicLinkURL := fmt.Sprintf("%s/verify-email?token=%s", e.frontendURL, token)

	log.Printf(`
========================================
MAGIC LINK EMAIL
========================================
To: %s
Subject: Log in to Linkup

Hi %s,

Click the link below to log in to your Linkup account:

%s

This link will expire in 15 minutes.

If you didn't request this email, you can safely ignore it.

========================================
`, email, name, magicLinkURL)

	// TODO: Replace with actual email sending code
	// Example with SendGrid:
	/*
		from := mail.NewEmail("Linkup", "noreply@linkup.com")
		subject := "Log in to Linkup"
		to := mail.NewEmail(name, email)
		plainTextContent := fmt.Sprintf("Click here to log in: %s", magicLinkURL)
		htmlContent := fmt.Sprintf("<p>Click <a href=\"%s\">here</a> to log in to Linkup.</p>", magicLinkURL)
		message := mail.NewSingleEmail(from, subject, to, plainTextContent, htmlContent)
		client := sendgrid.NewSendClient(os.Getenv("SENDGRID_API_KEY"))
		response, err := client.Send(message)
	*/
}

// SendWelcomeEmail sends a welcome email to new users
func (e *EmailService) SendWelcomeEmail(email, name string) {
	// TODO: Integrate with actual email service
	log.Printf(`
========================================
WELCOME EMAIL
========================================
To: %s
Subject: Welcome to Linkup!

Hi %s,

Welcome to Linkup! We're excited to have you on board.

Get started by creating or joining a team to start pinging your colleagues.

Best regards,
The Linkup Team

========================================
`, email, name)
}

// SendTeamInvite sends a team invitation email
func (e *EmailService) SendTeamInvite(email, teamName, token string) {
	// TODO: Integrate with actual email service
	inviteURL := fmt.Sprintf("%s/join?token=%s", e.frontendURL, token)

	log.Printf(`
========================================
TEAM INVITATION EMAIL
========================================
To: %s
Subject: You've been invited to join %s on Linkup

Hi,

You've been invited to join the team "%s" on Linkup!

Click the link below to accept the invitation:

%s

This invitation will expire in 7 days.

If you don't have a Linkup account yet, you'll be able to create one after clicking the link.

========================================
`, email, teamName, teamName, inviteURL)
}
