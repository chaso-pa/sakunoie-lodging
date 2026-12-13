---
title: Privacy policy
description: How Saku no Ie (host-occupied simple lodging) handles personal information. Effective December 15, 2026.
version: "2026-12-15"
effectiveDate: "2026-12-15"
placeholder: false
---

> The Japanese version of this policy is authoritative. This English translation is provided for reference only.

Saku no Ie (the "Facility") complies with the Act on the Protection of Personal Information (APPI) and other applicable laws and regulations, and handles guests' personal information as follows.

## 1. Operator

- Name: Saku no Ie (host-occupied simple lodging)
- Address: Yasuhara, Saku-shi, Nagano, Japan
- License under the Inns and Hotels Act: Nagano Prefecture Saku Health Center Directive No. 07-Sakuho-11-68
- Operator: 木村 紗耶華
- Contact (email): sakunoie.contact@chaso-pa.com

For inquiries, contacting us through Airbnb messages lets us check your booking and reply smoothly. Please use Airbnb messages whenever possible. If you would like to talk by phone, please also let us know through Airbnb messages.

## 2. Information we collect

### 2.1 Guest registration (guest register)

To keep the guest register required by the Inns and Hotels Act, the guest registration form on this website collects:

- Stay details: check-in and check-out dates, estimated arrival time, planned number of guests
- For each guest: full name, name in katakana (optional), address, phone number (optional), email address (required for the representative, optional for companions), whether the guest has an address in Japan
- Guests without an address in Japan: nationality and passport number

Under Article 8 of our Terms of Accommodation, the host checks your passport in person on arrival and takes a copy with a smartphone. The copy is kept in a secure place disconnected from any network, and only the administrator can view it. It is kept for the same period as the guest register. This website never collects passport images.

### 2.2 Records created during the process

- Booking information: the booking channel (such as Airbnb) and booking number that the host records when issuing the invitation link
- Invitation link: guest registration is possible only through the invitation link the host sends in an Airbnb message. We never store the secret value in the link itself; we store only its hash (SHA-256), the stay dates, the expiry, and when it was used
- Consent records: the versions of the Terms of Accommodation and this policy you agreed to, when you agreed to each, and when you registered
- Identity verification records: when the host verified your identity in person on arrival, and which administrator did so
- Edit link: a link for adding companions or correcting details after registration. We never store the secret value in the link itself; we store only its hash (SHA-256), its expiry, and when it was last used
- Operation records (audit log): the type of operation (registration, correction, export, etc.), its time, the type of actor, and the names of the changed fields. We do not record the values (names, passport numbers, etc.)
- Duplicate-submission prevention: to avoid creating the same registration twice, we keep a hash of each submission's identifier and the identifier of the created registration for 24 hours, then delete them

### 2.3 Post-stay survey

The survey is anonymous. We store only the answers, the facility, the survey version and the date of the answer (day only; no time of day), and never link them to a registration, a booking or a name. Please do not write anything that could identify you in the free-text fields.

### 2.4 Access information

- IP address: used only temporarily in server memory to prevent excessive access (rate limiting). It is not stored in the database or in logs
- Server logs: request ID, time, method, path, result and processing time. Logs contain no personal information such as names, passport numbers, invitation or edit links, or IP addresses
- Traffic passes through Cloudflare's network (section 6). Information collected by Cloudflare is handled under Cloudflare's privacy policy

### 2.5 Cookies and browser storage

- We do not use cookies, tags or tracking technologies for analytics or advertising
- We may use a cookie (`NEXT_LOCALE`) to remember your display language
- The values of invitation and edit links are stored only temporarily in the browser tab where you opened the link (sessionStorage) and disappear when you close the tab
- Cloudflare may set cookies to keep traffic secure

### 2.6 Administrator information

Sign-in to the admin console uses Firebase Authentication (provided by Google LLC). It applies only to administrators such as the host; guest information is never sent to Firebase.

## 3. Purposes of use

1. Creating and keeping the guest register required by the Inns and Hotels Act
1. Accepting stays, verifying identity on arrival, and contacting you about your stay
1. Issuing and managing invitation links for registration and edit links for adding to or correcting a registration
1. Responding to government agencies, the police, etc. as required by law
1. Operating the system securely, including preventing unauthorized access
1. Improving our service through aggregated (statistical) survey results

We do not use personal information beyond these purposes.

## 4. Retention periods

- Guest register (including passport copies): kept for 3 years under the Inns and Hotels Act
- Registrations that did not lead to a stay: 90 days from the planned check-out date
- Operation records (audit log): the same period as the guest register
- Edit links: valid until the end of the check-out day (facility local time). Records of expired links: 90 days after expiry
- Invitation links: links used for a registration are kept for the same period as the guest register; unused links for 90 days after expiry
- Duplicate-submission prevention records: 24 hours
- Anonymous survey: 5 years
- Backups: 30 days

Information past its retention period is deleted about once a month, unless the law requires us to keep it.

## 5. Provision to third parties

We do not provide personal information to third parties without your consent, except in the following cases (APPI Article 27(1)):

- When required by law (e.g. lawful inquiries from the police, requests from a health center under the Inns and Hotels Act)
- When necessary to protect a person's life, body or property and it is difficult to obtain your consent
- Other cases permitted by law

## 6. External services

We use the following external services to operate this website:

- Cloudflare, Inc.: content delivery (CDN), relaying traffic to our servers (Cloudflare Tunnel), and keeping traffic secure
- Google LLC: Firebase Authentication (administrator sign-in only)

Bookings and payments are made on Airbnb. Personal information about bookings and payments is handled by Airbnb under Airbnb's privacy policy. This website is not connected to Airbnb and does not import booking information automatically (the host records the booking number when issuing the invitation link).

## 7. Security measures

- All traffic is encrypted (TLS)
- Passport numbers are encrypted by the application (AES-256-GCM) before storage, and the encryption keys are managed separately from the database. The admin console and CSV export show only the last 4 digits
- Addresses, phone numbers and email addresses are masked in the admin console, and revealing them is recorded
- Only signed-in administrators who have been granted access to a facility can use the admin console
- For invitation and edit links, only a hash of the secret value is stored, and the links expire
- Logs contain no personal information, and access is rate-limited to prevent misuse

## 8. Requests for disclosure, etc.

You or your representative may request notification of the purpose of use, disclosure, correction, addition or deletion, suspension of use or erasure, suspension of provision to third parties, and disclosure of records of provision to third parties, for personal information the Facility holds. Please contact us through Airbnb messages or at the contact point in section 1 (Airbnb messages are the smoothest way). After confirming your identity, we will respond as required by law.

The guest register that must be kept under the Inns and Hotels Act may not be deletable during its retention period. You can add companions and correct some details yourself through the edit link until the end of the check-out day.

## 9. Changes to this policy

We may revise this policy to reflect changes in law or in our service. The revised policy will be posted on this page with its version and effective date. When you register, we record the version you agreed to.

## 10. Contact

For inquiries about the handling of personal information, contacting us through Airbnb messages lets us reply smoothly. If you cannot use Airbnb, please email us:

- Email: sakunoie.contact@chaso-pa.com

---

Version: 2026-12-15\
Effective date: December 15, 2026
