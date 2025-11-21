package services

import (
	"log"
)

type SMSService struct {
	twilioSID   string
	twilioToken string
	twilioPhone string
}

func NewSMSService(sid, token, phone string) *SMSService {
	return &SMSService{
		twilioSID:   sid,
		twilioToken: token,
		twilioPhone: phone,
	}
}

// SendVerificationCode sends a 6-digit verification code via SMS
func (s *SMSService) SendVerificationCode(phone, code string) {
	// TODO: Integrate with Twilio API
	// For now, log to console for development

	log.Printf(`
========================================
SMS VERIFICATION
========================================
To: %s
From: %s

Your Linkup verification code is: %s

This code will expire in 10 minutes.

========================================
`, phone, s.twilioPhone, code)

	// TODO: Replace with actual Twilio API call
	// Example with Twilio SDK:
	/*
		client := twilio.NewRestClientWithParams(twilio.ClientParams{
			Username: s.twilioSID,
			Password: s.twilioToken,
		})

		params := &twilioApi.CreateMessageParams{}
		params.SetTo(phone)
		params.SetFrom(s.twilioPhone)
		params.SetBody(fmt.Sprintf("Your Linkup verification code is: %s. This code will expire in 10 minutes.", code))

		resp, err := client.Api.CreateMessage(params)
		if err != nil {
			log.Printf("Error sending SMS: %v", err)
			return
		}

		log.Printf("SMS sent successfully. SID: %s", *resp.Sid)
	*/
}

// SendPingNotification sends a ping notification via SMS
func (s *SMSService) SendPingNotification(phone, fromName string) {
	// TODO: Integrate with Twilio API
	log.Printf(`
========================================
PING NOTIFICATION
========================================
To: %s

%s is pinging you on Linkup! Check the app to respond.

========================================
`, phone, fromName)
}

// SendSMS sends a generic SMS message
func (s *SMSService) SendSMS(phone, message string) {
	// TODO: Integrate with Twilio API
	log.Printf(`
========================================
SMS MESSAGE
========================================
To: %s
From: %s

%s

========================================
`, phone, s.twilioPhone, message)

	// TODO: Replace with actual Twilio API call
}
