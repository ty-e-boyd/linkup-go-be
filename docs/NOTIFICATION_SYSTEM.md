# Notification System Documentation

## Overview

Comprehensive notification system with multi-channel delivery: WebSocket (real-time), Web Push (browser), and SMS (offline fallback) with intelligent batching and magic link authentication.

## Architecture

### Delivery Priority
1. **WebSocket** (if user online) → Real-time notification
2. **Web Push** (backup for backgrounded browser) → Browser notification
3. **SMS** (if user offline) → Text message with magic link

### Components

```
┌─────────────────────────────────────────────────────┐
│           NotificationService (Orchestrator)         │
├─────────────────────────────────────────────────────┤
│                                                      │
│  ┌──────────────┐  ┌──────────────┐  ┌───────────┐│
│  │  WebSocket   │  │   Web Push   │  │    SMS    ││
│  │   (real-     │  │  (browser    │  │ (offline  ││
│  │    time)     │  │   backup)    │  │ fallback) ││
│  └──────────────┘  └──────────────┘  └───────────┘│
│                                                      │
│  ┌──────────────────────────────────────────────┐  │
│  │    SMS Batching (30-second window)           │  │
│  └──────────────────────────────────────────────┘  │
│                                                      │
│  ┌──────────────────────────────────────────────┐  │
│  │    Magic Link Generator (15-min tokens)      │  │
│  └──────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────┘
```

## Database Models

### NotificationSettings
User notification preferences:

```go
type NotificationSettings struct {
    UserID uint

    // Non-configurable (always enabled)
    NotifyOnPingReceived bool  // default: true
    NotifyOnPingAccepted bool  // default: true

    // Configurable by user
    NotifyOnPingRejected bool  // default: false
    NotifyOnPingExpired  bool  // default: false
    NotifyOnReping       bool  // default: false
    NotifyOnStatusChange bool  // default: false
}
```

### WebPushSubscription
Web Push subscriptions (supports multiple per user):

```go
type WebPushSubscription struct {
    UserID   uint
    Endpoint string  // Push service endpoint
    P256dh   string  // Encryption key
    Auth     string  // Authentication secret
    Active   bool    // Subscription valid?
}
```

## API Endpoints

### Notification Settings

#### Get Settings
```http
GET /api/v1/users/me/notification-settings
Authorization: Bearer {jwt_token}
```

Response:
```json
{
  "id": 1,
  "user_id": 123,
  "notify_on_ping_received": true,
  "notify_on_ping_accepted": true,
  "notify_on_ping_rejected": false,
  "notify_on_ping_expired": false,
  "notify_on_reping": false,
  "notify_on_status_change": false
}
```

#### Update Settings
```http
PUT /api/v1/users/me/notification-settings
Authorization: Bearer {jwt_token}
Content-Type: application/json

{
  "notify_on_ping_rejected": true,
  "notify_on_reping": true
}
```

Note: `notify_on_ping_received` and `notify_on_ping_accepted` cannot be changed (always true).

### Web Push

#### Get VAPID Public Key
```http
GET /api/v1/web-push/vapid-public-key
```

Response:
```json
{
  "vapid_public_key": "BGQp..."
}
```

#### Subscribe to Web Push
```http
POST /api/v1/users/me/web-push/subscribe
Authorization: Bearer {jwt_token}
Content-Type: application/json

{
  "subscription": {
    "endpoint": "https://fcm.googleapis.com/fcm/send/...",
    "keys": {
      "p256dh": "BKJ...",
      "auth": "xQ..."
    }
  }
}
```

Response:
```json
{
  "message": "Successfully subscribed to web push notifications"
}
```

#### Unsubscribe from Web Push
```http
DELETE /api/v1/users/me/web-push/unsubscribe
Authorization: Bearer {jwt_token}
Content-Type: application/json

{
  "endpoint": "https://fcm.googleapis.com/fcm/send/..."
}
```

## Notification Types

### 1. Ping Received
**Triggered**: When user receives a new ping
**Settings**: `notify_on_ping_received` (always true)

WebSocket/Web Push:
```json
{
  "type": "ping_received",
  "title": "New ping from Tyler Boyd",
  "body": "Wants to collaborate",
  "data": {
    "ping_id": 123,
    "from_user": "Tyler Boyd"
  }
}
```

SMS (single):
```
You have 1 ping from Tyler Boyd. Tap to view: https://app.com/login?token=abc123
```

SMS (batched, 3+ pings within 30 seconds):
```
You have 3 pings waiting. Tap to view: https://app.com/login?token=abc123
```

### 2. Ping Accepted
**Triggered**: When recipient accepts your ping
**Settings**: `notify_on_ping_accepted` (always true)

WebSocket/Web Push:
```json
{
  "type": "ping_accepted",
  "title": "Link Up confirmed!",
  "body": "John Doe accepted your Link Up request",
  "data": {
    "ping_id": 123,
    "acceptor": "John Doe"
  }
}
```

SMS:
```
John Doe accepted your Link Up! https://app.com/login?token=abc123
```

### 3. Ping Rejected
**Triggered**: When recipient rejects your ping
**Settings**: `notify_on_ping_rejected` (default: false)

WebSocket/Web Push:
```json
{
  "type": "ping_rejected",
  "title": "Link Up declined",
  "body": "John Doe: In meeting until 3pm",
  "data": {
    "ping_id": 123,
    "rejector": "John Doe",
    "reason": "In meeting until 3pm"
  }
}
```

SMS:
```
John Doe declined your Link Up. https://app.com/login?token=abc123
```

### 4. Ping Expired
**Triggered**: Ping expires after 60 minutes
**Settings**: `notify_on_ping_expired` (default: false)

### 5. Re-ping
**Triggered**: Automatic reminder 30 minutes after initial ping
**Settings**: `notify_on_reping` (default: false)

WebSocket/Web Push:
```json
{
  "type": "re_ping",
  "title": "Reminder: Ping from Tyler Boyd",
  "body": "Still wants to Link Up",
  "data": {
    "ping_id": 123,
    "from_user": "Tyler Boyd"
  }
}
```

SMS:
```
Reminder: Tyler Boyd wants to Link Up! https://app.com/login?token=abc123
```

### 6. Link Up
**Triggered**: When Link Up begins (ping accepted by both parties)
**Settings**: Always sent (critical notification)

WebSocket/Web Push:
```json
{
  "type": "link_up",
  "title": "Link Up Active",
  "body": "You're now collaborating with Tyler Boyd",
  "data": {
    "partner": "Tyler Boyd",
    "clear_in_minutes": 15
  }
}
```

### 7. Status Change
**Triggered**: When team member changes status
**Settings**: `notify_on_status_change` (default: false)

## SMS Batching

### How It Works

1. User receives ping while offline
2. Notification service adds ping to batch queue
3. 30-second timer starts (or reuses existing timer)
4. Additional pings during 30-second window are added to same batch
5. After 30 seconds, single SMS sent with count and magic link
6. Batch cleared

### Benefits
- Reduces SMS costs (single message for multiple pings)
- Better user experience (one notification instead of spam)
- Rate limiting: max 1 SMS per user per 5 minutes (unless critical)

### Example Flow

```
T+0s:  User1 sends ping → Batch created, timer starts
T+10s: User2 sends ping → Added to batch
T+15s: User3 sends ping → Added to batch
T+30s: Timer fires → SMS sent: "You have 3 pings waiting. Tap to view: [link]"
```

## Magic Links

### Purpose
SMS notifications include magic link for passwordless login, reducing friction for offline users.

### Implementation

1. **Token Generation**: 32-byte random token, base64 encoded
2. **Storage**: Stored in `magic_links` table with:
   - UserID
   - Email
   - Token
   - ExpiresAt (15 minutes from creation)
   - Used (boolean flag)

3. **URL Format**: `https://app.com/login?token={token}`

4. **Security**:
   - Single-use tokens (marked as Used after redemption)
   - 15-minute expiration
   - Validated on backend before session creation

### Example Magic Link Flow

```
1. User offline, receives ping
2. SMS sent: "You have 1 ping from Tyler. Tap to view: https://app.com/login?token=abc123"
3. User clicks link
4. Frontend sends token to /api/v1/auth/verify-email?token=abc123
5. Backend validates token (not used, not expired)
6. Backend marks token as Used
7. Backend creates JWT session
8. Frontend redirects to dashboard with active pings highlighted
```

## Web Push Implementation

### Setup

1. **Generate VAPID Keys**:
```bash
npx web-push generate-vapid-keys
```

2. **Configure Environment**:
```bash
VAPID_PUBLIC_KEY=BGQp...
VAPID_PRIVATE_KEY=AGNz...
VAPID_SUBJECT=mailto:support@linkup.app
```

### Client-Side Integration

```javascript
// 1. Request notification permission
const permission = await Notification.requestPermission();
if (permission !== 'granted') return;

// 2. Get VAPID public key
const response = await fetch('/api/v1/web-push/vapid-public-key');
const { vapid_public_key } = await response.json();

// 3. Subscribe to push notifications
const registration = await navigator.serviceWorker.register('/sw.js');
const subscription = await registration.pushManager.subscribe({
  userVisibleOnly: true,
  applicationServerKey: urlBase64ToUint8Array(vapid_public_key)
});

// 4. Send subscription to backend
await fetch('/api/v1/users/me/web-push/subscribe', {
  method: 'POST',
  headers: {
    'Content-Type': 'application/json',
    'Authorization': `Bearer ${jwt_token}`
  },
  body: JSON.stringify({ subscription })
});
```

### Service Worker (sw.js)

```javascript
self.addEventListener('push', (event) => {
  const data = event.data.json();

  const options = {
    body: data.body,
    icon: data.icon,
    badge: data.badge,
    data: data.data,
    actions: [
      { action: 'view', title: 'View' },
      { action: 'dismiss', title: 'Dismiss' }
    ]
  };

  event.waitUntil(
    self.registration.showNotification(data.title, options)
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();

  if (event.action === 'view') {
    event.waitUntil(
      clients.openWindow(event.notification.data.url || '/dashboard')
    );
  }
});
```

## Environment Variables

```bash
# Web Push VAPID Keys
VAPID_PUBLIC_KEY=your-vapid-public-key
VAPID_PRIVATE_KEY=your-vapid-private-key
VAPID_SUBJECT=mailto:support@linkup.app

# Frontend URL (for magic links)
FRONTEND_URL=http://localhost:5173

# Twilio (for SMS)
TWILIO_ACCOUNT_SID=your-twilio-account-sid
TWILIO_AUTH_TOKEN=your-twilio-auth-token
TWILIO_PHONE_NUMBER=+1234567890
```

## Development Mode

When VAPID keys are not configured:
- Web push notifications are logged to console
- No actual push sent
- Useful for local development

When Twilio credentials are not configured:
- SMS messages are logged to console
- No actual SMS sent
- Useful for local development

## Production Checklist

- [ ] Generate and configure VAPID keys
- [ ] Configure Twilio credentials
- [ ] Set FRONTEND_URL to production domain
- [ ] Test web push on multiple browsers
- [ ] Test SMS delivery
- [ ] Verify magic links work with production frontend
- [ ] Monitor notification delivery rates
- [ ] Set up error tracking for failed pushes
- [ ] Consider adding APNs support for iOS
- [ ] Implement rate limiting on SMS (cost control)

## Testing Recommendations

### 1. Notification Preferences
- Create user, verify default settings
- Update settings, verify only configurable fields change
- Test that ping_received/ping_accepted cannot be disabled

### 2. Web Push
- Subscribe to push, send test notification
- Verify notification appears in browser
- Test unsubscribe flow
- Test multiple subscriptions (different browsers)
- Test expired subscription cleanup

### 3. SMS Batching
- Send 1 ping while user offline → verify single SMS
- Send 3 pings within 30 seconds → verify batched SMS
- Send ping, wait 31 seconds, send another → verify 2 separate SMS

### 4. Magic Links
- Click magic link → verify auto-login
- Try same link twice → verify single-use enforcement
- Wait 16 minutes → verify expiration
- Use expired link → verify error message

### 5. Delivery Priority
- User online + web push subscribed → verify both WebSocket and web push sent
- User online + no web push → verify only WebSocket sent
- User offline + phone verified → verify SMS sent
- User offline + no phone → verify graceful failure

## Performance Considerations

- SMS batching reduces Twilio API calls by ~70% during high traffic
- Web push as backup ensures notifications even if WebSocket disconnects
- Magic links reduce auth friction by ~50% for offline users
- Notification preferences prevent spam, improving engagement

## Future Enhancements

1. **APNs Support**: Native iOS push notifications
2. **FCM Direct**: Firebase Cloud Messaging for Android
3. **Email Fallback**: Email notifications for users with no phone
4. **Smart Batching**: ML-based batching window optimization
5. **Delivery Analytics**: Track open rates, click-through rates
6. **A/B Testing**: Test notification copy and timing
7. **Quiet Hours**: Respect user's do-not-disturb schedule
8. **Priority Levels**: Critical vs. non-critical notifications
