package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

const defaultNotificationChannel = "email"

// BuildNotificationMessage menyusun subjek dan isi email notifikasi secara murni
// dari snapshot payload outbox dan data user tanpa dependensi I/O maupun framework.
func BuildNotificationMessage(
	eventType string,
	payload model.RegistrationOutboxPayload,
	user model.User,
) (model.NotificationMessage, error) {
	recipient := strings.TrimSpace(user.Email)
	if recipient == "" {
		recipient = strings.TrimSpace(payload.Email)
	}
	if recipient == "" {
		return model.NotificationMessage{}, errors.New("alamat email penerima kosong")
	}

	displayName := strings.TrimSpace(user.Username)
	if displayName == "" {
		displayName = strings.TrimSpace(payload.Username)
	}
	if displayName == "" {
		displayName = "Peserta"
	}

	startTimeText := "-"
	if payload.StartTime != nil {
		startTimeText = payload.StartTime.UTC().Format("02 Jan 2006 15:04 UTC")
	}

	venueText := strings.TrimSpace(payload.EventVenue)
	if venueText == "" {
		venueText = "-"
	}

	switch eventType {
	case model.OutboxEventTicketSend:
		if payload.MovedFrom != nil {
			return model.NotificationMessage{
				Channel:   defaultNotificationChannel,
				Recipient: recipient,
				Subject:   fmt.Sprintf("[EventSeat] Pembaruan E-Tiket (Pindah Sesi): %s", payload.EventTitle),
				Body: fmt.Sprintf(
					"Halo %s,\n\nPerpindahan sesi Anda untuk acara \"%s\" telah dikonfirmasi.\nSesi baru: %s\nLokasi: %s\nWaktu mulai: %s\nKode tiket: %s\n(Pindah dari sesi #%d)\n",
					displayName,
					payload.EventTitle,
					payload.SessionName,
					venueText,
					startTimeText,
					payload.TicketCode,
					*payload.MovedFrom,
				),
			}, nil
		}

		return model.NotificationMessage{
			Channel:   defaultNotificationChannel,
			Recipient: recipient,
			Subject:   fmt.Sprintf("[EventSeat] E-Tiket Anda: %s", payload.EventTitle),
			Body: fmt.Sprintf(
				"Halo %s,\n\nPendaftaran Anda untuk acara \"%s\" berhasil.\nSesi: %s\nLokasi: %s\nWaktu mulai: %s\nKode tiket: %s\n\nTunjukkan kode tiket ini saat check-in di lokasi.\n",
				displayName,
				payload.EventTitle,
				payload.SessionName,
				venueText,
				startTimeText,
				payload.TicketCode,
			),
		}, nil

	case model.OutboxEventReminderH1:
		return model.NotificationMessage{
			Channel:   defaultNotificationChannel,
			Recipient: recipient,
			Subject:   fmt.Sprintf("[EventSeat] Pengingat H-1 Acara: %s", payload.EventTitle),
			Body: fmt.Sprintf(
				"Halo %s,\n\nMengingatkan bahwa sesi \"%s\" pada acara \"%s\" akan dimulai besok.\nLokasi: %s\nWaktu mulai: %s\nKode tiket: %s\n\nSampai jumpa di lokasi acara!\n",
				displayName,
				payload.SessionName,
				payload.EventTitle,
				venueText,
				startTimeText,
				payload.TicketCode,
			),
		}, nil

	case model.OutboxEventRegistrationCancelled:
		return model.NotificationMessage{
			Channel:   defaultNotificationChannel,
			Recipient: recipient,
			Subject:   fmt.Sprintf("[EventSeat] Konfirmasi Pembatalan Tiket: %s", payload.EventTitle),
			Body: fmt.Sprintf(
				"Halo %s,\n\nTiket Anda (%s) untuk sesi \"%s\" pada acara \"%s\" telah dibatalkan.\nKuota kursi telah dikembalikan.\n",
				displayName,
				payload.TicketCode,
				payload.SessionName,
				payload.EventTitle,
			),
		}, nil

	default:
		return model.NotificationMessage{}, fmt.Errorf("jenis event notifikasi tidak dikenal: %q", eventType)
	}
}

// ShouldSendReminder memvalidasi apakah pengingat H-1 masih relevan untuk dikirim:
// pendaftaran harus masih berstatus active dan masih berada pada sesi yang sama.
func ShouldSendReminder(regStatus string, regSessionID, payloadSessionID int) bool {
	return regStatus == model.RegistrationStatusActive && regSessionID == payloadSessionID
}
