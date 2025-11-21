# Linkup Authentication API

Complete authentication system using magic link (passwordless) authentication with email and phone verification.

## Authentication Flow

1. User registers with name, email, phone (optionally creates a team)
2. System sends magic link to email and 6-digit code to phone
3. User clicks magic link to verify email and receive session token
4. User enters SMS code to verify phone
5. Both verifications required for full app access
6. Sessions last 7 days, only one active session per user at a time

## Endpoints

### Public Endpoints (No Authentication Required)

#### POST /api/v1/auth/register
Register a new user account.

**Request Body:**
```json
{
  "name": "Tyler Boyd",
  "email": "tyler@example.com",
  "phone": "+15551234567",
  "team_name": "Resto Athletic"  // optional
}
```

**Success Response (201):**
```json
{
  "message": "Account created successfully. Please check your email and phone for verification.",
  "user": {
    "id": 1,
    "name": "Tyler Boyd",
    "email": "tyler@example.com",
    "email_verified": false,
    "phone_verified": false
  }
}
```

**Error Responses:**
- `400 Bad Request`: Invalid email or phone format
- `409 Conflict`: Email already registered

**Notes:**
- Phone must be in E.164 format (e.g., +15551234567)
- Magic link sent to email (expires in 15 minutes)
- 6-digit verification code sent to phone (expires in 10 minutes)
- If team_name provided, creates team with user as admin

---

#### GET /api/v1/auth/verify-email?token={token}
Verify email address via magic link.

**Query Parameters:**
- `token`: Magic link token from email

**Success Response (200):**
```json
{
  "message": "Email verified successfully",
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "user": {
    "id": 1,
    "name": "Tyler Boyd",
    "email": "tyler@example.com",
    "email_verified": true,
    "phone_verified": false
  }
}
```

**Error Responses:**
- `400 Bad Request`: Token missing
- `401 Unauthorized`: Invalid or expired token

**Notes:**
- Sets session cookie (7 days, HttpOnly)
- Returns JWT token for Authorization header
- Invalidates any previous sessions (single session enforcement)

---

#### POST /api/v1/auth/login
Request magic link for existing user.

**Request Body:**
```json
{
  "email": "tyler@example.com"
}
```

**Success Response (200):**
```json
{
  "message": "Magic link sent to your email"
}
```

**Notes:**
- Does not reveal if email exists (security measure)
- Magic link expires in 15 minutes

---

#### POST /api/v1/auth/resend-email
Resend email verification link.

**Request Body:**
```json
{
  "email": "tyler@example.com"
}
```

**Success Response (200):**
```json
{
  "message": "Verification email sent"
}
```

**Error Responses:**
- `429 Too Many Requests`: Rate limit exceeded (max 3 per 10 minutes)

---

### Protected Endpoints (Authentication Required)

All protected endpoints require either:
- Session cookie (set automatically after email verification)
- OR Authorization header: `Bearer {jwt_token}`

#### POST /api/v1/auth/verify-phone
Verify phone number with SMS code.

**Request Body:**
```json
{
  "code": "123456"
}
```

**Success Response (200):**
```json
{
  "message": "Phone verified successfully"
}
```

**Error Responses:**
- `401 Unauthorized`: Invalid or expired code

---

#### POST /api/v1/auth/resend-sms
Resend phone verification code.

**Request Body:** (none)

**Success Response (200):**
```json
{
  "message": "Verification code sent"
}
```

**Error Responses:**
- `429 Too Many Requests`: Rate limit exceeded (max 3 per 10 minutes)

---

#### POST /api/v1/auth/logout
Invalidate current session.

**Request Body:** (none)

**Success Response (200):**
```json
{
  "message": "Logged out successfully"
}
```

**Notes:**
- Clears session cookie
- Invalidates session server-side
- Forces re-authentication on next request

---

#### GET /api/v1/auth/me
Get current authenticated user's information.

**Success Response (200):**
```json
{
  "user": {
    "id": 1,
    "name": "Tyler Boyd",
    "email": "tyler@example.com",
    "phone": "+15551234567",
    "email_verified": true,
    "phone_verified": true,
    "current_status": "available",
    "status_message": null,
    "status_until": null,
    "created_at": "2025-01-15T10:30:00Z"
  }
}
```

---

## Authentication Middleware

The `RequireAuth()` middleware validates:

1. JWT token from cookie or Authorization header
2. Token not expired (7 days)
3. Session is user's active session (matches LastSessionID)

If any check fails, returns `401 Unauthorized`.

**Usage Example:**
```go
router.GET("/protected", authMiddleware.RequireAuth(), handler)
```

**Getting User ID in Handler:**
```go
userID, exists := middleware.GetUserID(c)
if !exists {
    c.JSON(401, gin.H{"error": "Not authenticated"})
    return
}
```

---

## Session Management

### Single Session Enforcement
- When user logs in, new session ID generated
- Stored in `user.LastSessionID` in database
- Previous sessions automatically invalidated
- Ensures only one active session per user

### Session Duration
- 7 days from creation
- Automatically enforced by JWT expiration
- User must re-authenticate after expiration

---

## Rate Limiting

Verification resends (email and SMS):
- **Limit**: 3 attempts per 10 minutes per user
- **Response**: `429 Too Many Requests`
- **Reset**: After 10 minutes

---

## Security Features

1. **Passwordless**: No passwords to leak or crack
2. **Magic Links**: One-time use, 15-minute expiration
3. **SMS Codes**: 6 digits, 10-minute expiration
4. **JWT Tokens**: HS256 signing, 7-day expiration
5. **HttpOnly Cookies**: Prevents XSS attacks
6. **Single Session**: Invalidates old sessions on new login
7. **Rate Limiting**: Prevents verification abuse
8. **Email Privacy**: Doesn't reveal if email exists on login

---

## Testing with Console Stubs

Email and SMS services currently log to console for development:

**Email Magic Link:**
```
========================================
MAGIC LINK EMAIL
========================================
To: tyler@example.com
Subject: Log in to Linkup

Hi Tyler Boyd,

Click the link below to log in to your Linkup account:

http://localhost:5173/auth/verify?token=abc123...

This link will expire in 15 minutes.
========================================
```

**SMS Verification:**
```
========================================
SMS VERIFICATION
========================================
To: +15551234567

Your Linkup verification code is: 123456

This code will expire in 10 minutes.
========================================
```

---

## Integration TODOs

### Email Service
Replace console logging in `/internal/services/email.go`:
- Integrate SendGrid, AWS SES, or similar
- Configure API keys in `.env`
- Add HTML email templates

### SMS Service
Replace console logging in `/internal/services/sms.go`:
- Integrate Twilio SDK
- Configure credentials in `.env`
- Handle delivery failures

### Production Configuration
- Set `FRONTEND_URL` to production domain
- Enable secure cookies (HTTPS only)
- Update CORS allowed origins
- Rotate JWT secret regularly
