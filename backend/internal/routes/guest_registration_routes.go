package routes

import (
	"net/http"

	"github.com/chaso-pa/sakunoie-lodging/backend/internal/handlers"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/middlewares"
	"github.com/danielgtaylor/huma/v2"
)

var (
	editTokenSecurity  = []map[string][]string{{"editToken": {}}}
	invitationSecurity = []map[string][]string{{"invitationToken": {}}}
)

func SetupGuestRegistrationRoutes(api huma.API, reg *handlers.GuestRegistrationHandlers, manage *handlers.GuestManageHandlers) {
	huma.Register(api, huma.Operation{
		OperationID:   "create-guest-registration",
		Method:        http.MethodPost,
		Path:          "/guest-registrations",
		Summary:       "Submit a guest registration",
		Description:   "Creates one registration with 1..N guests in one transaction. Requires the host's invitation token as `Authorization: Bearer` (never in the body or a query string) and Idempotency-Key. The facility and both stay dates must equal the invitation's (422 invitation_dates_mismatch); no token → 401 invitation_required; unknown, malformed or revoked → 401 invitation_invalid; expired (after the end of the check-out day in facility time) → 410 invitation_expired; already used by another submission → 409 invitation_used. The invitation is single-use and is consumed in the same transaction. 201 on create; 200 on an idempotent replay of the same key and body with the same invitation, which returns a new additional edit token, or edit_token=null with code=edit_link_unavailable when 3 links are active or the host reissued the link. Same key with a different body or another invitation → 409 idempotency_conflict.",
		Tags:          []string{"Guest registrations"},
		DefaultStatus: http.StatusCreated,
		Security:      invitationSecurity,
		Responses: map[string]*huma.Response{
			"200": {
				Description: "Idempotent replay (same Idempotency-Key and body)",
				Content: map[string]*huma.MediaType{"application/json": {
					Schema: &huma.Schema{Ref: "#/components/schemas/CreateGuestRegistrationResult"},
				}},
			},
		},
		Middlewares: huma.Middlewares{middlewares.InvitationToken},
		Errors: []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusConflict, http.StatusGone,
			http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}, reg.CreateGuestRegistration)

	manageOp := func(op huma.Operation) huma.Operation {
		op.Tags = []string{"Guest manage"}
		op.Security = editTokenSecurity
		op.Middlewares = huma.Middlewares{middlewares.EditToken}
		return op
	}

	huma.Register(api, manageOp(huma.Operation{
		OperationID: "get-manage-registration",
		Method:      http.MethodGet,
		Path:        "/guest-registrations/manage",
		Summary:     "Get the registration for an edit token",
		Description: "Minimal masked summary. Passport numbers are never returned (last 4 only). Cache-Control: no-store.",
		Errors:      []int{http.StatusUnauthorized, http.StatusGone, http.StatusTooManyRequests},
	}), manage.GetManageRegistration)

	huma.Register(api, manageOp(huma.Operation{
		OperationID: "patch-manage-registration",
		Method:      http.MethodPatch,
		Path:        "/guest-registrations/manage",
		Summary:     "Correct low-risk registration fields",
		Description: "Allowlist: estimated_arrival_time, booking_source, booking_reference, planned_guest_count (>= registered, <= facility max_guests). Requires If-Match.",
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusGone,
			http.StatusPreconditionFailed, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}), manage.PatchManageRegistration)

	huma.Register(api, manageOp(huma.Operation{
		OperationID: "add-manage-companions",
		Method:      http.MethodPost,
		Path:        "/guest-registrations/manage/guests",
		Summary:     "Add companions",
		Description: "Appends companions transactionally; registered + new must not exceed planned_guest_count (409 capacity_exceeded).",
		Errors: []int{http.StatusUnauthorized, http.StatusConflict, http.StatusGone,
			http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}), manage.AddCompanions)

	huma.Register(api, manageOp(huma.Operation{
		OperationID: "patch-manage-guest",
		Method:      http.MethodPatch,
		Path:        "/guest-registrations/manage/guests/{guest_public_id}",
		Summary:     "Correct a companion",
		Description: "Companions only: full_name, name_kana, address, phone, email. The representative and identity fields → 403 field_not_editable. Requires If-Match.",
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone,
			http.StatusPreconditionFailed, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}), manage.PatchManageGuest)

	huma.Register(api, manageOp(huma.Operation{
		OperationID:   "create-passport-image-ticket",
		Method:        http.MethodPost,
		Path:          "/guest-registrations/manage/guests/{guest_public_id}/passport-image-tickets",
		Summary:       "Get an upload ticket for a passport photo",
		Description:   "Signs a short-lived (10 min, never past the edit link) image-post-gateway upload ticket for one guest without a Japanese address (otherwise 403 field_not_editable). The browser posts the photo to upload_url with the ticket as Authorization: Bearer, then sends the gateway's receipt to passport-image-receipts. At most 3 unfinished tickets and 5 stored photos per guest (409 upload_limit_reached). 404 when the upload is not configured. Cache-Control: no-store.",
		DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict,
			http.StatusGone, http.StatusTooManyRequests},
	}), manage.CreatePassportImageTicket)

	huma.Register(api, manageOp(huma.Operation{
		OperationID: "record-passport-image-receipt",
		Method:      http.MethodPost,
		Path:        "/guest-registrations/manage/passport-image-receipts",
		Summary:     "Record a passport photo upload",
		Description: "Verifies the receipt signed by image-post-gateway (issuer, audience, signature) and marks the matching upload of this registration as stored. A receipt of another registration, or with another path, is 422 receipt_invalid; recording the same receipt again returns the summary; another file for a recorded upload is 409 receipt_conflict. Does not change the registration version (ETag). 404 when the upload is not configured.",
		Errors: []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusConflict, http.StatusGone,
			http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}), manage.RecordPassportImageReceipt)
}
