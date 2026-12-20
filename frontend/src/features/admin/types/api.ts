/** Admin API shapes (backend/api/openapi.yaml, tag Admin). */

export type AdminFacility = {
  id: number;
  code: string;
  name: string;
  timezone: string;
  max_guests: number;
  is_active: boolean;
};

export type AdminRegistrationRow = {
  public_id: string;
  facility: { id: number; code: string; name: string };
  check_in_date: string;
  check_out_date: string;
  booking_source: string | null;
  booking_reference: string | null;
  representative_name: string;
  planned_guest_count: number;
  registered_count: number;
  remaining_count: number;
  is_complete: boolean;
  identity_verified: boolean;
  identity_verified_at: string | null;
  submitted_at: string;
};

export type AdminLedgerMetrics = { registrations: number; guests: number; incomplete: number; verified: number };

export type AdminRegistrationList = {
  items: AdminRegistrationRow[];
  page: number;
  page_size: number;
  total: number;
  metrics: AdminLedgerMetrics;
};

export type AdminGuest = {
  public_id: string;
  is_representative: boolean;
  full_name: string;
  name_kana: string | null;
  address: string;
  phone: string | null;
  email: string | null;
  has_japan_address: boolean;
  nationality: string | null;
  passport_last4: string | null;
  /** Passport photos stored on the NAS through image-post-gateway (not served by the API). */
  passport_images: number;
  passport_image_last_uploaded_at: string | null;
};

export type AdminRegistrationDetail = {
  public_id: string;
  facility: AdminFacility;
  check_in_date: string;
  check_out_date: string;
  estimated_arrival_time: string | null;
  planned_guest_count: number;
  capacity_snapshot: number;
  registered_count: number;
  remaining_count: number;
  is_complete: boolean;
  booking_source: string | null;
  booking_reference: string | null;
  terms_version: string;
  privacy_version: string;
  submitted_at: string;
  identity_verified: boolean;
  identity_verified_at: string | null;
  active_edit_links: number;
  edit_link_expires_at: string | null;
  revealed: boolean;
  version: string;
  guests: AdminGuest[];
};

export type AdminPatchGuest = {
  public_id: string;
  is_representative?: true;
  full_name?: string;
  name_kana?: string;
  address?: string;
  phone?: string;
  email?: string;
  has_japan_address?: boolean;
  nationality?: string;
  passport_number?: string;
};

export type AdminPatchRegistration = {
  check_in_date?: string;
  check_out_date?: string;
  estimated_arrival_time?: string;
  planned_guest_count?: number;
  capacity_override?: boolean;
  booking_source?: string;
  booking_reference?: string;
  guests?: AdminPatchGuest[];
};

export type ReissueEditLinkResult = { edit_token: string; edit_token_expires_at: string; expired: boolean };

export type LedgerFilter = { facilityId?: number; from?: string; to?: string; q?: string; page?: number };

/** GET /admin/surveys/summary — aggregates only; free text is never returned. */
export type SurveyCount = { value: string; count: number };

export type SurveyQuestionSummary = {
  code: string;
  type: 'rating_1_5' | 'single_choice' | 'multi_choice' | 'text';
  answered: number;
  /** answered < min_responses: mean and counts are null. */
  suppressed: boolean;
  mean: number | null;
  counts: SurveyCount[] | null;
};

export type SurveySummary = {
  survey_version: string;
  from: string | null;
  to: string | null;
  total: number;
  min_responses: number;
  questions: SurveyQuestionSummary[];
};

export type SurveySummaryFilter = { facilityId?: number; from?: string; to?: string };

/** Derived invitation status (backend `models.Invitation*`). */
export type InvitationStatus = 'active' | 'used' | 'expired' | 'revoked';

export type AdminInvitation = {
  public_id: string;
  facility: { id: number; code: string; name: string };
  check_in_date: string;
  check_out_date: string;
  booking_reference: string | null;
  note: string | null;
  status: InvitationStatus;
  expires_at: string;
  used_at: string | null;
  revoked_at: string | null;
  registration_public_id: string | null;
  created_at: string;
};

export type AdminInvitationList = { items: AdminInvitation[]; page: number; page_size: number; total: number };

export type InvitationFilter = { facilityId?: number; status?: InvitationStatus; page?: number };

export type CreateInvitationInput = {
  facility_id: number;
  check_in_date: string;
  check_out_date: string;
  booking_reference?: string;
  note?: string;
};

/** The token is returned once; it is never stored by the server and cannot be fetched again. */
export type CreateInvitationResult = {
  invitation: AdminInvitation;
  invitation_token: string;
  invitation_url_path: string;
};
