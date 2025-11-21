# Google Calendar Integration API

Complete Google Calendar integration with OAuth flow, real-time availability checking, and secure token storage.

## Overview

The calendar integration allows users to:
1. Connect their Google Calendar via OAuth
2. Check availability in real-time before pings
3. Block pings when in meetings
4. Show next available time to pingers

**Key Features:**
- OAuth 2.0 with Google Calendar API
- AES-GCM encrypted token storage
- Real-time freebusy queries
- Automatic token refresh
- Graceful degradation on API failures

---

## Setup

### Google Cloud Console

1. Create project at https://console.cloud.google.com
2. Enable Google Calendar API
3. Create OAuth 2.0 credentials
4. Add authorized redirect URI: `http://localhost:8080/api/v1/auth/google/callback`
5. Copy Client ID and Client Secret

### Environment Variables

Add to `.env`:
```bash
GOOGLE_CLIENT_ID=your-client-id.apps.googleusercontent.com
GOOGLE_CLIENT_SECRET=your-client-secret
GOOGLE_REDIRECT_URI=http://localhost:8080/api/v1/auth/google/callback
ENCRYPTION_KEY=your-32-byte-encryption-key-here!
```

**Important:** `ENCRYPTION_KEY` must be exactly 32 bytes for AES-256.

---

## Endpoints

### POST /api/v1/users/me/google-calendar/connect
Initiate Google Calendar OAuth flow.

**Authentication**: Required

**Success Response (200):**
```json
{
  "auth_url": "https://accounts.google.com/o/oauth2/v2/auth?client_id=...",
  "message": "Open this URL to connect your Google Calendar"
}
```

**Frontend Flow:**
```javascript
const response = await fetch('/api/v1/users/me/google-calendar/connect', {
  method: 'POST',
  headers: { 'Authorization': `Bearer ${token}` }
});

const { auth_url } = await response.json();

// Open auth URL in popup or new tab
window.open(auth_url, '_blank');
```

---

### GET /api/v1/auth/google/callback
Handle Google OAuth callback (called by Google, not directly by client).

**Query Parameters:**
- `code`: Authorization code from Google
- `state`: User ID (CSRF protection)

**Success**: Redirects to `http://localhost:5173/dashboard?calendar=connected`

**Error Responses:**
- `400 Bad Request`: Missing code or state
- `401 Unauthorized`: Invalid OAuth state

**Security:**
- State parameter contains user ID
- Validated against expected value to prevent CSRF
- Authorization code exchanged for access + refresh tokens
- Tokens encrypted before database storage

---

### DELETE /api/v1/users/me/google-calendar
Disconnect Google Calendar integration.

**Authentication**: Required

**Success Response (200):**
```json
{
  "message": "Google Calendar disconnected successfully"
}
```

**Notes:**
- Clears encrypted tokens from database
- User will need to re-authenticate to reconnect
- Does not revoke tokens on Google side

---

### GET /api/v1/users/me/google-calendar/status
Check if Google Calendar is connected.

**Authentication**: Required

**Success Response (200):**
```json
{
  "connected": true
}
```

**Use Case:**
```javascript
// Check before showing calendar features
const { connected } = await fetchCalendarStatus();

if (connected) {
  showCalendarFeatures();
} else {
  showConnectButton();
}
```

---

## Calendar Availability Check

### Service Method: CheckUserAvailability

Used internally before creating pings to check if recipient is available.

**Function Signature:**
```go
func (s *CalendarService) CheckUserAvailability(userID uint) (*AvailabilityResult, error)
```

**Return Type:**
```go
type AvailabilityResult struct {
    Available    bool       // Can receive pings
    NextFreeTime *time.Time // When user will be free
    Message      string     // User-friendly message
}
```

**Scenarios:**

**1. No Calendar Connected**
```json
{
  "available": true,
  "message": "No calendar connected"
}
```

**2. User is Free**
```json
{
  "available": true,
  "message": "No meetings scheduled"
}
```

**3. User in Meeting**
```json
{
  "available": false,
  "next_free_time": "2024-01-15T15:00:00Z",
  "message": "In meeting until 3:00pm"
}
```

---

## Integration with Ping System

Before creating a ping, check recipient availability:

```go
// In ping creation handler
availability, err := calendarService.CheckUserAvailability(toUserID)
if err != nil {
    // Handle error - default to available
    availability = &AvailabilityResult{Available: true}
}

if !availability.Available {
    c.JSON(http.StatusBadRequest, gin.H{
        "error": availability.Message,
        "next_free_time": availability.NextFreeTime,
    })
    return
}

// Proceed with ping creation
```

**Frontend Handling:**
```javascript
try {
  await createPing(userId);
} catch (error) {
  if (error.next_free_time) {
    const freeTime = new Date(error.next_free_time);
    showMessage(`${userName} is ${error.error}. Free at ${formatTime(freeTime)}`);
  } else {
    showMessage(error.error);
  }
}
```

---

## Security Features

### Token Encryption

All OAuth tokens are encrypted using AES-256-GCM before storage.

**Encryption Process:**
1. Generate random nonce (12 bytes)
2. Encrypt token with AES-GCM
3. Prepend nonce to ciphertext
4. Base64 encode for database storage

**Database Storage:**
```sql
users.google_calendar_token   -- Encrypted access token
users.google_calendar_refresh  -- Encrypted refresh token
```

### CSRF Protection

OAuth state parameter contains user ID:
- Generated: `state = userID`
- Validated: `if state != expectedUserID { reject }`

### Token Refresh

Access tokens automatically refreshed when expired:
```go
// OAuth2 library handles refresh automatically
client := oauth2Config.Client(ctx, token)

// If token refreshed, save new access token
if token.AccessToken != originalAccessToken {
    saveNewAccessToken(token.AccessToken)
}
```

---

## API Implementation Details

### Google Calendar API v3

**Endpoint Used:** `calendar.freebusy.query`

**Request:**
```json
{
  "timeMin": "2024-01-15T14:00:00Z",
  "timeMax": "2024-01-15T14:05:00Z",
  "items": [{"id": "primary"}]
}
```

**Response:**
```json
{
  "calendars": {
    "primary": {
      "busy": [
        {
          "start": "2024-01-15T14:00:00Z",
          "end": "2024-01-15T15:00:00Z"
        }
      ]
    }
  }
}
```

**Scopes Required:**
- `https://www.googleapis.com/auth/calendar.readonly`

---

## Error Handling & Graceful Degradation

### API Failure Strategy

If Google Calendar API fails, treat user as **available**:

```go
calendarService, err := calendar.NewService(...)
if err != nil {
    // API unavailable - graceful degradation
    return &AvailabilityResult{Available: true}, nil
}
```

**Rationale:**
- Better to allow pings than block incorrectly
- Calendar integration is optional feature
- Users can still set manual status

### Token Decryption Failure

If token decryption fails:
```go
accessToken, err := decrypt(encryptedToken)
if err != nil {
    // Treat as no calendar connected
    return &AvailabilityResult{Available: true}, nil
}
```

### Rate Limiting

Google Calendar API limits:
- 1,000,000 queries per day
- 10 queries per second per user

**Mitigation:**
- Only check on ping initiation (not background)
- Cache availability for 1-2 minutes (future enhancement)

---

## OAuth Flow Diagram

```
1. User clicks "Connect Calendar"
   ↓
2. POST /api/v1/users/me/google-calendar/connect
   ↓
3. Returns auth_url
   ↓
4. Frontend opens auth_url in popup
   ↓
5. User authenticates with Google
   ↓
6. Google redirects to /api/v1/auth/google/callback?code=xyz&state=123
   ↓
7. Backend exchanges code for tokens
   ↓
8. Tokens encrypted and stored in database
   ↓
9. Redirect to dashboard with success
   ↓
10. Frontend closes popup, shows "Connected"
```

---

## Testing

### Manual OAuth Flow

1. Start server: `go run cmd/server/main.go`
2. Call connect endpoint:
   ```bash
   curl -X POST http://localhost:8080/api/v1/users/me/google-calendar/connect \
     -H "Authorization: Bearer $TOKEN"
   ```
3. Open returned `auth_url` in browser
4. Grant calendar permissions
5. Verify redirect to dashboard

### Test Availability Check

```go
// In your code
availability, _ := calendarService.CheckUserAvailability(userID)

if !availability.Available {
    fmt.Printf("User busy until %s\n", availability.NextFreeTime.Format("3:04pm"))
}
```

### Verify Token Encryption

```bash
# Check database - tokens should be base64 encrypted strings
SELECT google_calendar_token FROM users WHERE id = 1;
# Output: "abcd1234encrypted..." (not readable)
```

---

## Frontend Integration Example

### Connect Calendar Button

```javascript
async function connectCalendar() {
  const response = await fetch('/api/v1/users/me/google-calendar/connect', {
    method: 'POST',
    headers: { 'Authorization': `Bearer ${token}` }
  });

  const { auth_url } = await response.json();

  // Open in popup
  const popup = window.open(auth_url, 'google-auth', 'width=500,height=600');

  // Poll for completion
  const checkPopup = setInterval(() => {
    if (popup.closed) {
      clearInterval(checkPopup);
      checkCalendarStatus();
    }
  }, 500);
}

async function checkCalendarStatus() {
  const response = await fetch('/api/v1/users/me/google-calendar/status', {
    headers: { 'Authorization': `Bearer ${token}` }
  });

  const { connected } = await response.json();

  if (connected) {
    showMessage('Calendar connected successfully!');
    updateUI();
  }
}
```

### Ping with Availability Check

```javascript
async function sendPing(toUserId) {
  try {
    const response = await fetch('/api/v1/pings', {
      method: 'POST',
      headers: {
        'Authorization': `Bearer ${token}`,
        'Content-Type': 'application/json'
      },
      body: JSON.stringify({ to_user_id: toUserId })
    });

    if (!response.ok) {
      const error = await response.json();
      throw error;
    }

    showMessage('Ping sent!');
  } catch (error) {
    if (error.next_free_time) {
      const freeTime = new Date(error.next_free_time);
      showMessage(`User is in a meeting. Free at ${formatTime(freeTime)}`);
    } else {
      showMessage(error.error || 'Failed to send ping');
    }
  }
}
```

---

## Production Considerations

### Token Security

1. **Encryption Key Management**:
   - Use secrets manager (AWS Secrets Manager, HashiCorp Vault)
   - Rotate encryption keys periodically
   - Never commit keys to version control

2. **Token Revocation**:
   - Implement token revocation on Google side on disconnect
   - Use `revokeToken()` method from oauth2 library

### Performance

1. **Availability Caching**:
   - Cache freebusy results for 1-2 minutes
   - Reduces API calls by 95%+

2. **Batch Queries**:
   - Query multiple users in single freebusy call
   - Useful for team dashboard

### Monitoring

Log important events:
- OAuth connections/disconnections
- API failures
- Token refresh events
- Availability check failures

---

## Common Issues

### "Invalid redirect URI"
- Ensure redirect URI in Google Console matches exactly
- Include protocol (http/https)
- No trailing slash

### "Access denied"
- User declined calendar permissions
- Re-initiate OAuth flow

### "Token expired"
- Access token expired
- Refresh token should auto-refresh
- If refresh fails, user must reconnect

### Encryption errors
- Check ENCRYPTION_KEY is exactly 32 bytes
- Verify key hasn't changed (existing tokens won't decrypt)

---

## API Limits & Quotas

Google Calendar API limits per project:
- **Queries per day**: 1,000,000
- **Queries per 100 seconds per user**: 1,000
- **Queries per second per user**: 10

**Estimation:**
- 1000 active users × 50 pings/day = 50,000 queries/day
- Well within limits for most applications

**Monitoring:**
Use Google Cloud Console to track quota usage.
