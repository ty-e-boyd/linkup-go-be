# User Status API

Complete user status system with real-time updates, automatic resets, and ping availability control.

## Status Types

Users can set one of five status values:

- **available**: Ready to receive pings (default)
- **deep_work**: Focused work, can receive pings but indicates busy
- **dnd**: Do Not Disturb - blocks all pings
- **remote**: Working remotely - blocks all pings
- **custom**: Custom status with user-defined message

## Status Features

1. **Custom Messages**: Attach messages to any status
2. **Temporary Status**: Set `status_until` for auto-expiration
3. **Midnight Reset**: All statuses reset to "available" at midnight UTC
4. **Ping Blocking**: DND and Remote statuses block incoming pings
5. **Real-time Sync**: Status changes broadcast via WebSocket to team members

## Endpoints

### GET /api/v1/users/me/status
Get the current user's status.

**Authentication**: Required

**Success Response (200):**
```json
{
  "status": "deep_work",
  "status_message": "Debugging production issue",
  "status_until": "2024-01-15T17:00:00Z"
}
```

**Notes:**
- `status_message` is null if no message set
- `status_until` is null for permanent status

---

### PUT /api/v1/users/me/status
Update the current user's status.

**Authentication**: Required

**Request Body:**
```json
{
  "status": "deep_work",
  "status_message": "Debugging prod issue",
  "status_until": "2024-01-15T17:00:00Z"
}
```

**Field Details:**
- `status` (required): Must be one of: `available`, `deep_work`, `dnd`, `remote`, `custom`
- `status_message` (optional): Custom message, **required** if status is `custom`
- `status_until` (optional): Timestamp for automatic reset, must be in the future

**Success Response (200):**
```json
{
  "message": "Status updated successfully",
  "status": {
    "status": "deep_work",
    "status_message": "Debugging prod issue",
    "status_until": "2024-01-15T17:00:00Z"
  }
}
```

**Error Responses:**
- `400 Bad Request`: Invalid status value
- `400 Bad Request`: Custom status requires message
- `400 Bad Request`: status_until must be in future

**Side Effects:**
- Broadcasts status change to all team members via WebSocket
- If status is DND or Remote, user cannot receive pings

---

### GET /api/v1/teams/:id/members/statuses
Get current status for all team members.

**Authentication**: Required
**Authorization**: Must be team member

**Success Response (200):**
```json
{
  "statuses": [
    {
      "user_id": 123,
      "name": "Tyler Boyd",
      "email": "tyler@example.com",
      "status": "available",
      "status_message": null,
      "status_until": null
    },
    {
      "user_id": 124,
      "name": "Jane Smith",
      "email": "jane@example.com",
      "status": "deep_work",
      "status_message": "In meeting",
      "status_until": "2024-01-15T15:00:00Z"
    },
    {
      "user_id": 125,
      "name": "Bob Johnson",
      "email": "bob@example.com",
      "status": "dnd",
      "status_message": "Focus time - no pings",
      "status_until": null
    }
  ]
}
```

**Error Responses:**
- `403 Forbidden`: Not a team member
- `404 Not Found`: Team doesn't exist

**Notes:**
- Used to populate team dashboard
- Shows real-time status for all members
- Useful for seeing team availability at a glance

---

## WebSocket Integration

### Connection

**Endpoint**: `GET /ws`
**Authentication**: Required (via JWT token or session cookie)

**Connection Example (JavaScript):**
```javascript
const token = localStorage.getItem('auth_token');
const ws = new WebSocket(`ws://localhost:8080/ws?token=${token}`);

ws.onopen = () => {
  console.log('WebSocket connected');
};

ws.onmessage = (event) => {
  const message = JSON.parse(event.data);
  handleMessage(message);
};

ws.onerror = (error) => {
  console.error('WebSocket error:', error);
};

ws.onclose = () => {
  console.log('WebSocket disconnected');
};
```

---

### Status Update Message

When a user updates their status, all team members receive:

```json
{
  "type": "status_updated",
  "user_id": 123,
  "status": "deep_work",
  "status_message": "Debugging issue"
}
```

**Frontend Handling:**
```javascript
function handleMessage(message) {
  switch (message.type) {
    case 'status_updated':
      updateUserStatus(message.user_id, {
        status: message.status,
        status_message: message.status_message
      });
      break;

    case 'ping_received':
      // Handle ping notification
      break;
  }
}
```

---

## Background Worker

### Status Reset Worker

Runs every hour and performs two operations:

**1. Expired Status Reset**
- Checks for users with `status_until` in the past
- Resets status to "available"
- Clears status message and status_until

**2. Midnight Reset**
- Resets all users to "available" at midnight UTC
- Clears all status messages and status_until values
- **Note**: Current implementation uses UTC timezone

**Production Improvement:**
```
// TODO: Add timezone support
1. Add `timezone` field to User model (default: "UTC")
2. Calculate midnight in each user's timezone
3. Reset statuses at their local midnight
4. Update worker to handle per-user timezone logic
```

**Worker Logs:**
```
Status reset worker started
Running status reset checks...
Reset 3 expired statuses
Reset 12 statuses at midnight
```

---

## Status and Ping Availability

### Ping Blocking Rules

User **CANNOT** receive pings when status is:
- `dnd` (Do Not Disturb)
- `remote` (Working remotely)

User **CAN** receive pings when status is:
- `available`
- `deep_work`
- `custom`

**Service Method:**
```go
canReceive, err := statusService.CanReceivePing(userID)
if !canReceive {
    return errors.New("user cannot receive pings at this time")
}
```

---

## Common Use Cases

### Set Temporary Deep Work Status
```json
PUT /api/v1/users/me/status
{
  "status": "deep_work",
  "status_message": "Focus time - coding sprint",
  "status_until": "2024-01-15T17:00:00Z"
}
```

Result: Status automatically resets to "available" at 5pm

---

### Set Permanent DND Status
```json
PUT /api/v1/users/me/status
{
  "status": "dnd",
  "status_message": "OOO - on vacation"
}
```

Result: Status stays DND until manually changed or midnight reset

---

### Set Custom Status with Message
```json
PUT /api/v1/users/me/status
{
  "status": "custom",
  "status_message": "At the gym - back in 1 hour"
}
```

Note: Custom status **requires** status_message

---

### Reset to Available
```json
PUT /api/v1/users/me/status
{
  "status": "available"
}
```

Result: Clears message and status_until

---

## Real-time Dashboard Example

**Frontend Implementation:**

```javascript
// Initial load: fetch all team member statuses
async function loadTeamStatuses(teamId) {
  const response = await fetch(`/api/v1/teams/${teamId}/members/statuses`, {
    headers: { 'Authorization': `Bearer ${token}` }
  });

  const { statuses } = await response.json();
  renderTeamDashboard(statuses);
}

// Real-time updates via WebSocket
ws.onmessage = (event) => {
  const message = JSON.parse(event.data);

  if (message.type === 'status_updated') {
    updateDashboardUser(message.user_id, {
      status: message.status,
      status_message: message.status_message
    });
  }
};

// Update status UI
function updateDashboardUser(userId, statusData) {
  const userCard = document.querySelector(`[data-user-id="${userId}"]`);
  userCard.className = `user-card status-${statusData.status}`;

  const statusBadge = userCard.querySelector('.status-badge');
  statusBadge.textContent = formatStatus(statusData.status);

  const statusMessage = userCard.querySelector('.status-message');
  statusMessage.textContent = statusData.status_message || '';
}
```

---

## Status Display Recommendations

### Visual Indicators

- **available**: Green dot / "Available"
- **deep_work**: Yellow dot / "Deep Work"
- **dnd**: Red dot / "Do Not Disturb"
- **remote**: Blue dot / "Remote"
- **custom**: Purple dot / Custom message

### Status Message Display

```javascript
function formatStatusDisplay(user) {
  const emoji = {
    available: '🟢',
    deep_work: '🟡',
    dnd: '🔴',
    remote: '🔵',
    custom: '🟣'
  };

  let display = `${emoji[user.status]} ${user.name}`;

  if (user.status_message) {
    display += ` - ${user.status_message}`;
  }

  if (user.status_until) {
    const until = new Date(user.status_until);
    display += ` (until ${formatTime(until)})`;
  }

  return display;
}
```

---

## Validation Rules

### Status Field
- Must be one of: `available`, `deep_work`, `dnd`, `remote`, `custom`
- Case-sensitive
- Enum validation on both client and server

### Status Message
- Optional for all statuses except `custom`
- **Required** for `custom` status
- Maximum length: 255 characters (recommended)
- Can be null or empty string for non-custom statuses

### Status Until
- Must be a valid ISO 8601 timestamp
- Must be in the future
- Optional (null = permanent status)
- Automatically resets status when time passes

---

## Error Handling

All status endpoints return consistent error format:

```json
{
  "error": "Descriptive error message"
}
```

Common errors:
- `400 Bad Request` - Invalid input or validation failure
- `401 Unauthorized` - Not authenticated
- `403 Forbidden` - Not authorized (not team member)
- `500 Internal Server Error` - Server error

---

## Performance Considerations

1. **WebSocket Scaling**: Current implementation broadcasts to all connected clients. For large teams, filter by team membership.

2. **Status Reset Worker**: Runs hourly. For precise midnight resets per timezone, consider:
   - Running every 15 minutes
   - Checking only users in timezones approaching midnight
   - Caching timezone calculations

3. **Database Indexes**: Ensure indexes on:
   - `users.status_until` (for expired status queries)
   - `team_members.team_id` (for team status queries)

---

## Testing

### Manual Testing

1. **Set Status**:
   ```bash
   curl -X PUT http://localhost:8080/api/v1/users/me/status \
     -H "Authorization: Bearer $TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"status":"deep_work","status_message":"Testing"}'
   ```

2. **Get Status**:
   ```bash
   curl http://localhost:8080/api/v1/users/me/status \
     -H "Authorization: Bearer $TOKEN"
   ```

3. **Team Statuses**:
   ```bash
   curl http://localhost:8080/api/v1/teams/1/members/statuses \
     -H "Authorization: Bearer $TOKEN"
   ```

### WebSocket Testing

Use a WebSocket client tool or browser console:

```javascript
const ws = new WebSocket('ws://localhost:8080/ws');
ws.onmessage = (e) => console.log('Message:', JSON.parse(e.data));
```

Then update status in another tab and watch for real-time updates.
