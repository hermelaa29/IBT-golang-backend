package notify

import (
	"bytes"
	"embed"
	"fmt"
	htmltmpl "html/template"
	"mime/multipart"
	"net/textproto"
	texttmpl "text/template"

	"addis-eats-api/internal/order"
)

//go:embed templates/*
var templateFS embed.FS

var (
	confirmTextTmpl = texttmpl.Must(texttmpl.ParseFS(templateFS, "templates/order_confirmation.txt"))
	confirmHTMLTmpl = htmltmpl.Must(htmltmpl.ParseFS(templateFS, "templates/order_confirmation.html"))
)

type orderTemplateData struct {
	OrderID     string
	Customer    string
	Area        string
	Status      string
	TotalSantim int
	Items       []order.OrderItem
}

// RenderOrderConfirmation renders both text/plain and text/html (UTF-8) parts from embedded
// templates and assembles a multipart/alternative MIME message.
func RenderOrderConfirmation(ord order.Order) (Message, error) {
	data := orderTemplateData{
		OrderID:     ord.ID,
		Customer:    ord.Customer,
		Area:        ord.Area,
		Status:      ord.Status,
		TotalSantim: ord.TotalSantim,
		Items:       ord.Items,
	}

	var textBuf bytes.Buffer
	if err := confirmTextTmpl.Execute(&textBuf, data); err != nil {
		return Message{}, fmt.Errorf("render text template: %w", err)
	}

	var htmlBuf bytes.Buffer
	if err := confirmHTMLTmpl.Execute(&htmlBuf, data); err != nil {
		return Message{}, fmt.Errorf("render html template: %w", err)
	}

	boundary, mimeBody, err := buildMultipartAlternative(textBuf.String(), htmlBuf.String())
	if err != nil {
		return Message{}, err
	}

	return Message{
		Key:      "order_confirmed:" + ord.ID,
		OrderID:  ord.ID,
		Subject:  fmt.Sprintf("Addis Eats Order %s Confirmation", ord.ID),
		TextBody: textBuf.String(),
		HTMLBody: htmlBuf.String(),
		MIMEBody: mimeBody,
		Boundary: boundary,
	}, nil
}

func buildMultipartAlternative(textBody, htmlBody string) (string, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	textHdr := textproto.MIMEHeader{}
	textHdr.Set("Content-Type", "text/plain; charset=UTF-8")
	tp, err := mw.CreatePart(textHdr)
	if err != nil {
		return "", "", err
	}
	if _, err := tp.Write([]byte(textBody)); err != nil {
		return "", "", err
	}

	htmlHdr := textproto.MIMEHeader{}
	htmlHdr.Set("Content-Type", "text/html; charset=UTF-8")
	hp, err := mw.CreatePart(htmlHdr)
	if err != nil {
		return "", "", err
	}
	if _, err := hp.Write([]byte(htmlBody)); err != nil {
		return "", "", err
	}

	if err := mw.Close(); err != nil {
		return "", "", err
	}
	return mw.Boundary(), buf.String(), nil
}
