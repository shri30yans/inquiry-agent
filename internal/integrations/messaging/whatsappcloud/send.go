package whatsappcloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

// Send implements messaging.Sender.
//
// Nothing is persisted here, including no record of the send: the caller owns the
// messages row and the reconciliation, and an adapter that wrote its own row would
// create a second record of a delivery that the workflow which asked for it cannot
// correlate with.
//
// The delivery answer comes from classifySend, which reads how far the exchange
// got rather than only whether it failed. Once the request body has left this
// process, a dropped connection or an expired deadline means Meta may have queued
// the message, and a blind retry sends the customer a second message.
func (a *Adapter) Send(ctx context.Context, acct messaging.Account, creds messaging.Credentials, msg messaging.OutboundMessage) (messaging.SendResult, error) {
	// A failure before the transport reports the state the transport would report
	// for the same position in the exchange: nothing reached Meta, so the result
	// says rejected rather than leaving the zero value, which is Unknown and would
	// send the caller off to reconcile a send that never happened.
	settings, err := settingsFor(acct)
	if err != nil {
		return notSubmitted(err), err
	}
	if err := requireCredential(creds); err != nil {
		return notSubmitted(err), err
	}
	payload, err := buildSendRequest(acct, msg, a.deps.Limits)
	if err != nil {
		return notSubmitted(err), fmt.Errorf("%w: %v", messaging.ErrNotSubmitted, err)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return notSubmitted(err), fmt.Errorf("%w: encode request: %v", messaging.ErrNotSubmitted, err)
	}

	endpoint := settings.endpoint("messages")
	result := a.do(ctx, http.MethodPost, endpoint, creds.AccessToken, body)
	send := classifySend(result)

	a.log(ctx, sendLevel(send.State), "whatsapp send",
		slog.String("account_id", acct.ID),
		slog.String("state", send.State.String()),
		slog.Int("provider_error_code", send.ProviderErrorCode),
		slog.String("provider_message_id", send.ProviderMessageID),
	)
	switch {
	case send.State == messaging.SendStateUnknown:
		return send, fmt.Errorf("%w: %s", messaging.ErrDeliveryUnknown, send.Detail)
	case send.State == messaging.SendStateRejected && result.Stage == stageNotStarted:
		// Nothing was submitted, so the caller may retry without reconciling. This
		// is the case ErrNotSubmitted exists to distinguish from a refusal that
		// means the message itself was rejected.
		return send, fmt.Errorf("%w: %v", messaging.ErrNotSubmitted, result.Cause)
	case isRateLimit(result):
		// A refusal to retry now is not a fault in the message, so it travels as an
		// error: the job layer requeues it with backoff instead of failing it.
		return send, fmt.Errorf("%w: %s", messaging.ErrRateLimited, send.Detail)
	default:
		return send, nil
	}
}

// notSubmitted describes a send that stopped before the transport: the provider
// never saw a byte, so there is no delivery to reconcile.
func notSubmitted(cause error) messaging.SendResult {
	return classifySend(apiResult{Stage: stageNotStarted, Cause: cause})
}

// sendRequest is the Cloud API messages body. The payload type is a tag plus one
// keyed object, so the wire shape keeps that split instead of a map the encoder
// cannot be proven correct against.
type sendRequest struct {
	MessagingProduct string `json:"messaging_product"`
	RecipientType    string `json:"recipient_type,omitempty"`
	To               string `json:"to"`
	Type             string `json:"type"`

	Text     *textPayload     `json:"text,omitempty"`
	Image    *mediaSource     `json:"image,omitempty"`
	Video    *mediaSource     `json:"video,omitempty"`
	Audio    *mediaSource     `json:"audio,omitempty"`
	Document *mediaSource     `json:"document,omitempty"`
	Sticker  *mediaSource     `json:"sticker,omitempty"`
	Template *templatePayload `json:"template,omitempty"`

	// Context quotes an inbound message, which is how a reply is presented to the
	// customer. The key is "context" with a single message_id, not a reply_to list.
	Context *replyContext `json:"context,omitempty"`
}

type textPayload struct {
	PreviewURL bool   `json:"preview_url,omitempty"`
	Body       string `json:"body"`
}

type replyContext struct {
	MessageID string `json:"message_id"`
}

// mediaSource is one attachment reference. Exactly one of ID or Link is set: the
// provider requires one and refuses a body that names both.
type mediaSource struct {
	ID       string `json:"id,omitempty"`
	Link     string `json:"link,omitempty"`
	Caption  string `json:"caption,omitempty"`
	Filename string `json:"filename,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
}

type templatePayload struct {
	Name       string              `json:"name"`
	Language   templateLanguage    `json:"language"`
	Components []templateComponent `json:"components,omitempty"`
}

type templateLanguage struct {
	Code string `json:"code"`
}

type templateComponent struct {
	Type       string              `json:"type"`
	Parameters []templateParameter `json:"parameters,omitempty"`
}

type templateParameter struct {
	Type     string       `json:"type"`
	Text     string       `json:"text,omitempty"`
	Image    *mediaSource `json:"image,omitempty"`
	Video    *mediaSource `json:"video,omitempty"`
	Document *mediaSource `json:"document,omitempty"`
}

// buildSendRequest validates intent against the provider's shape and produces the
// body. Every rejection here is a message that cannot have reached Meta, so the
// caller may retry without reconciling.
func buildSendRequest(acct messaging.Account, msg messaging.OutboundMessage, limits messaging.Limits) (sendRequest, error) {
	to, err := recipientAddress(msg.To)
	if err != nil {
		return sendRequest{}, err
	}
	req := sendRequest{
		MessagingProduct: messagingProduct,
		RecipientType:    "individual",
		To:               to,
	}
	if id := strings.TrimSpace(msg.ReplyToProviderMessageID); id != "" {
		req.Context = &replyContext{MessageID: id}
	}

	set := func(kind string, src *mediaSource) error {
		req.Type = kind
		switch messaging.MediaKind(kind) {
		case messaging.MediaImage:
			req.Image = src
		case messaging.MediaVideo:
			req.Video = src
		case messaging.MediaAudio:
			req.Audio = src
		case messaging.MediaDocument:
			req.Document = src
		case messaging.MediaSticker:
			req.Sticker = src
		default:
			return fmt.Errorf("whatsappcloud: outbound media kind %q is not one of image, video, audio, document or sticker", kind)
		}
		return nil
	}

	// Exactly one payload, chosen in this order rather than by counting fields, so
	// a caller that set both a body and a template gets the template refusal
	// message rather than an ambiguous "too many payloads".
	switch {
	case msg.Template != nil && (msg.Text != "" || msg.Media != nil):
		return sendRequest{}, errors.New("whatsappcloud: a template send carries no free text or standalone media; put variables in BodyParameters and a media header in Template.Header")
	case msg.Template != nil:
		payload, err := buildTemplate(*msg.Template, limits)
		if err != nil {
			return sendRequest{}, err
		}
		req.Type = "template"
		req.Template = payload
	case msg.Media != nil:
		src, err := mediaSourceFor(*msg.Media, msg.Text)
		if err != nil {
			return sendRequest{}, err
		}
		// set is what validates the kind, so the check lives in one place rather
		// than being repeated here and drifting.
		if err := set(string(msg.Media.Kind), src); err != nil {
			return sendRequest{}, err
		}
	case msg.Text != "":
		if len(msg.Text) > limits.MaxTextBytes {
			return sendRequest{}, fmt.Errorf("whatsappcloud: message is %d bytes, over the %d byte text ceiling; send a link or split the reply",
				len(msg.Text), limits.MaxTextBytes)
		}
		req.Type = "text"
		req.Text = &textPayload{Body: msg.Text, PreviewURL: msg.PreviewURL}
	default:
		return sendRequest{}, errors.New("whatsappcloud: an outbound message needs text, media or a template")
	}
	return req, nil
}

// buildTemplate maps the contract's template onto Meta's components: positional
// body variables, and an optional media header.
func buildTemplate(t messaging.Template, limits messaging.Limits) (*templatePayload, error) {
	if strings.TrimSpace(t.Name) == "" {
		return nil, errors.New("whatsappcloud: a template send needs the approved template name")
	}
	if strings.TrimSpace(t.Language) == "" {
		return nil, fmt.Errorf("whatsappcloud: template %q needs a language code, e.g. en_US", t.Name)
	}
	payload := &templatePayload{
		Name:     t.Name,
		Language: templateLanguage{Code: t.Language},
	}
	if t.Header != nil {
		param, err := headerParameter(*t.Header)
		if err != nil {
			return nil, err
		}
		payload.Components = append(payload.Components, templateComponent{Type: "header", Parameters: []templateParameter{param}})
	}
	if len(t.BodyParameters) > 0 {
		params := make([]templateParameter, 0, len(t.BodyParameters))
		for _, v := range t.BodyParameters {
			if len(v) > limits.MaxTextBytes {
				return nil, fmt.Errorf("whatsappcloud: template variable is %d bytes, over the %d byte ceiling", len(v), limits.MaxTextBytes)
			}
			params = append(params, templateParameter{Type: "text", Text: v})
		}
		payload.Components = append(payload.Components, templateComponent{Type: "body", Parameters: params})
	}
	return payload, nil
}

// mediaSourceFor validates one attachment reference against the provider's rule
// that a media object names either an uploaded id or a fetchable link, never both.
//
// Both cases are refused rather than resolved by a preference: a caller that set
// both has no way to know which file the customer received, and a body that names
// both is a provider rejection this process could have answered for free.
func mediaSourceFor(ref messaging.MediaRef, caption string) (*mediaSource, error) {
	switch {
	case ref.ID == "" && ref.Link == "":
		return nil, errors.New("whatsappcloud: an outbound media needs either a provider media id or a publicly reachable link")
	case ref.ID != "" && ref.Link != "":
		return nil, errors.New("whatsappcloud: an outbound media carries both a provider media id and a link; set exactly one")
	case ref.ID != "":
		return &mediaSource{ID: ref.ID, Caption: caption}, nil
	default:
		return &mediaSource{Link: ref.Link, Filename: ref.Filename, MimeType: ref.MimeType, Caption: caption}, nil
	}
}

// headerParameter builds a template header parameter. A text header is not
// supported: the approved header text is part of the template itself, so only
// variable media headers need a parameter.
func headerParameter(media messaging.MediaRef) (templateParameter, error) {
	src, err := mediaSourceFor(media, "")
	if err != nil {
		return templateParameter{}, err
	}
	param := templateParameter{}
	switch media.Kind {
	case messaging.MediaImage:
		param.Type, param.Image = "image", src
	case messaging.MediaVideo:
		param.Type, param.Video = "video", src
	case messaging.MediaDocument:
		param.Type, param.Document = "document", src
	default:
		return templateParameter{}, fmt.Errorf("whatsappcloud: template header media kind %q must be image, video or document", media.Kind)
	}
	return param, nil
}

// sendResponse is the Cloud API answer to a messages POST.
type sendResponse struct {
	MessagingProduct string `json:"messaging_product"`
	Contacts         []struct {
		Input string `json:"input"`
		WaID  string `json:"wa_id"`
	} `json:"contacts"`
	Messages []struct {
		ID string `json:"id"`
	} `json:"messages"`
}

// classifySend decides what the provider actually confirmed.
func classifySend(r apiResult) messaging.SendResult {
	switch {
	case r.Stage == stageNotStarted:
		// No server ever received the request, so a retry cannot duplicate a
		// message and there is nothing to reconcile.
		return messaging.SendResult{State: messaging.SendStateRejected, Detail: safeDetail(r)}

	case r.Stage == stageBodyWritten:
		// The bytes went out and the answer never came back.
		return messaging.SendResult{State: messaging.SendStateUnknown, Detail: safeDetail(r)}

	case r.StatusCode >= statusInternalError:
		// A server-side failure arrived as an answer, but Meta may have queued the
		// message before it failed. That is unknowable from here, so it is the same
		// decision as a dropped connection: reconcile, do not retry blind.
		return messaging.SendResult{State: messaging.SendStateUnknown, Detail: safeDetail(r)}

	case r.StatusCode >= http.StatusOK && r.StatusCode < http.StatusMultipleChoices:
		var resp sendResponse
		if err := json.Unmarshal(r.Body, &resp); err != nil {
			return messaging.SendResult{State: messaging.SendStateUnknown,
				Detail: "the provider answered 2xx with a body that could not be parsed: " + redact(truncateOneLine(err.Error(), 200))}
		}
		if len(resp.Messages) == 0 || strings.TrimSpace(resp.Messages[0].ID) == "" {
			// A success with no message id names nothing to reconcile a later
			// webhook against, so it is reported as unknown rather than as a
			// delivery this platform can prove.
			return messaging.SendResult{State: messaging.SendStateUnknown,
				Detail: "the provider accepted the message but returned no message id"}
		}
		res := messaging.SendResult{
			State:             messaging.SendStateAcceptedByProvider,
			ProviderMessageID: resp.Messages[0].ID,
		}
		if len(resp.Contacts) > 0 {
			res.Recipient = messaging.Contact{
				ProviderID: resp.Contacts[0].WaID,
				Address:    messaging.NormalizeNumberIdentity(resp.Contacts[0].Input),
			}
		}
		return res

	default:
		return messaging.SendResult{
			State:             messaging.SendStateRejected,
			ProviderErrorCode: r.ProviderErr.Code,
			Detail:            safeDetail(r),
		}
	}
}

// sendLevel keeps a successful send quiet and raises anything an operator should
// look at.
func sendLevel(s messaging.SendState) slog.Level {
	switch s {
	case messaging.SendStateAcceptedByProvider:
		return slog.LevelDebug
	case messaging.SendStateRejected:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}
