# Artwork upload

```mermaid
sequenceDiagram
    autonumber
    participant Client as Portfolio admin
    participant Auth as Firebase Auth
    participant Go as Go API
    participant CDN as Cloudinary
    participant DB as Firestore
    Client->>Auth: Sign in
    Auth-->>Client: ID token
    Client->>Go: POST /api/artworks (bearer token, image and metadata)
    Go->>Go: Verify Firebase ID token and administrator UID
    alt Invalid token
        Go-->>Client: 401 Unauthorized
    else Valid token for another UID
        Go-->>Client: 403 Forbidden
    else Authorized administrator
        Go->>Go: Validate multipart fields and image
        Go->>DB: Check for equivalent slug
        alt Slug already exists
            Go-->>Client: 409 Conflict
        else Available
            Go->>CDN: Upload image
            CDN-->>Go: Secure URL, public ID and dimensions
            Go->>DB: Create slug reservation and artwork atomically
            alt Committed
                Go-->>Client: 201 Created with saved artwork
            else Save failed
                Go->>CDN: Roll back uploaded image
                Go-->>Client: 409 on conflict or 500 on storage failure
            end
        end
    end
```
