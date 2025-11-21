# Team Management API

Complete team management system with invitations, admin controls, and member management.

## Team Structure

- **Admin**: Team creator who can invite/remove members, update team, transfer admin rights
- **Members**: Users who can see team details and ping other members
- **Invitations**: Email-based invites with 7-day expiration
- **Single Admin**: Only one admin per team at a time

## Endpoints

### Team CRUD Operations

#### POST /api/v1/teams
Create a new team with the authenticated user as admin.

**Authentication**: Required

**Request Body:**
```json
{
  "name": "Resto Athletic",
  "icon_url": "https://example.com/icon.png"  // optional
}
```

**Success Response (201):**
```json
{
  "message": "Team created successfully",
  "team": {
    "id": 1,
    "name": "Resto Athletic",
    "icon_url": "https://example.com/icon.png",
    "admin_id": 123
  }
}
```

**Notes:**
- User is automatically added as team member
- User becomes team admin

---

#### GET /api/v1/teams
Get all teams the authenticated user is a member of.

**Authentication**: Required

**Success Response (200):**
```json
{
  "teams": [
    {
      "id": 1,
      "name": "Resto Athletic",
      "icon_url": "https://example.com/icon.png",
      "admin_id": 123,
      "member_count": 5
    },
    {
      "id": 2,
      "name": "Engineering",
      "icon_url": null,
      "admin_id": 456,
      "member_count": 12
    }
  ]
}
```

---

#### GET /api/v1/teams/:id
Get detailed team information including all members.

**Authentication**: Required
**Authorization**: Must be team member

**Success Response (200):**
```json
{
  "team": {
    "id": 1,
    "name": "Resto Athletic",
    "icon_url": "https://example.com/icon.png",
    "admin_id": 123,
    "member_count": 5,
    "members": [
      {
        "user_id": 123,
        "name": "Tyler Boyd",
        "email": "tyler@example.com",
        "current_status": "available",
        "status_message": null
      },
      {
        "user_id": 124,
        "name": "Jane Smith",
        "email": "jane@example.com",
        "current_status": "deep_work",
        "status_message": "In meeting until 3pm"
      }
    ]
  }
}
```

**Error Responses:**
- `403 Forbidden`: Not a team member
- `404 Not Found`: Team doesn't exist

---

#### PUT /api/v1/teams/:id
Update team details.

**Authentication**: Required
**Authorization**: Must be team admin

**Request Body:**
```json
{
  "name": "New Team Name",
  "icon_url": "https://example.com/new-icon.png"
}
```

**Success Response (200):**
```json
{
  "message": "Team updated successfully",
  "team": {
    "id": 1,
    "name": "New Team Name",
    "icon_url": "https://example.com/new-icon.png",
    "admin_id": 123
  }
}
```

**Error Responses:**
- `403 Forbidden`: Not team admin
- `404 Not Found`: Team doesn't exist

---

### Team Invitations

#### POST /api/v1/teams/:id/invite
Invite a user to join the team via email.

**Authentication**: Required
**Authorization**: Must be team admin

**Request Body:**
```json
{
  "email": "newmember@example.com"
}
```

**Success Response (200):**
```json
{
  "message": "Invitation sent successfully",
  "invite": {
    "email": "newmember@example.com",
    "expires_at": "2025-01-22T10:30:00Z"
  }
}
```

**Error Responses:**
- `403 Forbidden`: Not team admin
- `409 Conflict`: User already a team member

**Notes:**
- Invitation token sent via email
- Expires in 7 days
- Email logged to console in development

---

#### POST /api/v1/teams/join?token={token}
Accept team invitation.

**Authentication**: Optional (handles both logged-in and not-logged-in users)

**Query Parameters:**
- `token`: Invitation token from email

**Case 1: User not logged in**

**Success Response (200):**
```json
{
  "requires_auth": true,
  "team_name": "Resto Athletic",
  "email": "newmember@example.com",
  "token": "abc123...",
  "message": "Please log in or sign up to join this team"
}
```

**Frontend Flow:**
1. Redirect to login/signup page
2. After authentication, retry join with token
3. User will be auto-added to team

---

**Case 2: User logged in and email matches invite**

**Success Response (200):**
```json
{
  "message": "Successfully joined team",
  "team": {
    "id": 1,
    "name": "Resto Athletic",
    "icon_url": "https://example.com/icon.png"
  }
}
```

**Notes:**
- Invite marked as used
- User added as team member
- Can immediately start pinging team members

---

**Error Responses:**
- `400 Bad Request`: Token missing
- `401 Unauthorized`: Invalid or expired token

---

### Member Management

#### DELETE /api/v1/teams/:id/members/:userId
Remove a member from the team.

**Authentication**: Required
**Authorization**: Must be team admin

**Success Response (200):**
```json
{
  "message": "Member removed successfully"
}
```

**Error Responses:**
- `400 Bad Request`: Admin cannot remove themselves
- `403 Forbidden`: Not team admin
- `404 Not Found`: User not a team member

**Side Effects:**
- All active pings involving removed user are expired
- User can no longer access team or ping members

---

#### POST /api/v1/teams/:id/transfer-admin
Transfer admin rights to another team member.

**Authentication**: Required
**Authorization**: Must be current team admin

**Request Body:**
```json
{
  "new_admin_id": 124
}
```

**Success Response (200):**
```json
{
  "message": "Admin rights transferred successfully",
  "team": {
    "id": 1,
    "name": "Resto Athletic",
    "admin_id": 124
  }
}
```

**Error Responses:**
- `400 Bad Request`: New admin is not a team member
- `403 Forbidden`: Not team admin
- `404 Not Found`: Team doesn't exist

**Notes:**
- Original admin remains team member (not removed)
- New admin gains all admin privileges immediately

---

## Authorization Levels

### Public
- `POST /api/v1/teams/join` - Anyone with invite token

### Authenticated User
- `POST /api/v1/teams` - Create team
- `GET /api/v1/teams` - List your teams

### Team Member
- `GET /api/v1/teams/:id` - View team details

### Team Admin Only
- `PUT /api/v1/teams/:id` - Update team
- `POST /api/v1/teams/:id/invite` - Invite members
- `DELETE /api/v1/teams/:id/members/:userId` - Remove members
- `POST /api/v1/teams/:id/transfer-admin` - Transfer admin

---

## Team Invitation Flow

### Scenario 1: Existing User (Logged In)
1. Admin sends invite to user@example.com
2. User clicks link in email
3. System checks: user logged in ✓, email matches ✓
4. User added to team immediately
5. Redirected to team dashboard

### Scenario 2: Existing User (Not Logged In)
1. Admin sends invite to user@example.com
2. User clicks link in email
3. System returns `requires_auth: true`
4. Frontend shows login page
5. User logs in with magic link
6. After login, frontend retries join with token
7. User added to team
8. Redirected to team dashboard

### Scenario 3: New User (No Account)
1. Admin sends invite to newuser@example.com
2. User clicks link in email
3. System returns `requires_auth: true`
4. Frontend shows signup page with email pre-filled
5. User completes signup
6. After email verification, frontend retries join with token
7. User added to team
8. Redirected to team dashboard

---

## Database Model: TeamInvite

```go
type TeamInvite struct {
    ID        uint      // Primary key
    TeamID    uint      // Foreign key to teams
    Email     string    // Invited email address
    Token     string    // Unique invitation token (UUID)
    ExpiresAt time.Time // 7 days from creation
    Used      bool      // Marked true when accepted
    CreatedAt time.Time
}
```

**Indexes:**
- `token` (unique) - Fast invite lookup
- `team_id` - List team invites
- `email` - Check existing invites
- `expires_at` - Cleanup expired invites

---

## Security Features

1. **Admin-Only Actions**: Middleware enforces admin-only operations
2. **Member-Only Access**: Team details only visible to members
3. **Invite Expiration**: 7-day limit prevents stale invites
4. **Single Use**: Invites cannot be reused after acceptance
5. **Email Matching**: Invite email should match user account
6. **Self-Protection**: Admin cannot remove themselves

---

## Testing with Console Stubs

Team invitation emails are logged to console in development:

```
========================================
TEAM INVITATION EMAIL
========================================
To: newmember@example.com
Subject: You've been invited to join Resto Athletic on Linkup

Hi,

You've been invited to join the team "Resto Athletic" on Linkup!

Click the link below to accept the invitation:

http://localhost:5173/join?token=abc123...

This invitation will expire in 7 days.
========================================
```

---

## Common Workflows

### Create Team During Registration
```json
POST /api/v1/auth/register
{
  "name": "Tyler Boyd",
  "email": "tyler@example.com",
  "phone": "+15551234567",
  "team_name": "Resto Athletic"  // Creates team automatically
}
```

### Invite Multiple Members
```javascript
// Send invites to array of emails
const emails = ["user1@example.com", "user2@example.com", "user3@example.com"];

for (const email of emails) {
  await fetch(`/api/v1/teams/1/invite`, {
    method: 'POST',
    headers: { 'Authorization': `Bearer ${token}` },
    body: JSON.stringify({ email })
  });
}
```

### Handle Team Join in Frontend
```javascript
// Check if user needs auth
const response = await fetch(`/api/v1/teams/join?token=${token}`, {
  method: 'POST'
});

const data = await response.json();

if (data.requires_auth) {
  // Save token for later
  localStorage.setItem('pending_invite_token', token);
  // Redirect to login/signup
  router.push('/login');
} else {
  // Successfully joined
  router.push(`/teams/${data.team.id}`);
}
```

---

## Error Handling

All team endpoints return consistent error format:

```json
{
  "error": "Descriptive error message"
}
```

Common HTTP status codes:
- `200 OK` - Success
- `201 Created` - Team created
- `400 Bad Request` - Invalid input
- `401 Unauthorized` - Not authenticated
- `403 Forbidden` - Not authorized (not admin/member)
- `404 Not Found` - Team or member not found
- `409 Conflict` - Already exists (duplicate member)
- `500 Internal Server Error` - Server error
