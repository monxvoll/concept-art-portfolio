# Concept art portfolio

A masonry gallery for David Ponguta’s concept art, with project navigation, shareable artwork links and a downloadable résumé. A Go API stores metadata in Firestore and uploads media to Cloudinary. The frontend uses native JavaScript modules and has no build step.

## Run locally

1. Install Go 1.26.4 or a compatible newer toolchain.
2. Create a Firebase project with a Firestore database. Enable Email/Password authentication, create the administrator in Firebase Authentication, and copy their UID. Disable end-user account creation in the project’s authentication settings. For Identity Platform, the project setting is `client.permissions.disabledUserSignup`. [Google Cloud configuration reference](https://cloud.google.com/identity-platform/docs/reference/rest/v2/Config#Permissions)
3. Set the Firebase web configuration in `frontend/js/config.js` to match the project. This file also controls the artist name, contact information, categories and keyboard shortcut.
4. From the repository root, prepare the environment.

   ```sh
   cd backend
   cp env-example.env .env
   ```

5. Fill in `FIREBASE_PROJECT_ID`, `ADMIN_UID` and `CLOUDINARY_URL`. Use Google application default credentials with Firestore access. For a local service account file, set `GOOGLE_APPLICATION_CREDENTIALS` to its path. Keep credentials outside the frontend directory.
6. Start the API from the backend directory and open **http://localhost:8080/**.

   ```sh
   go run ./cmd/api
   ```

The server serves the gallery under `/frontend/` and its API under `/api`. Set `PORT` to change the listening port. Set an absolute `FRONTEND_DIR` if the binary runs outside the repository. A standalone frontend on a loopback host defaults to the API on port 8080. A frontend served by the Go server uses its own origin on any port. To point at a different API, set `window.APP_CONFIG.apiUrl` before the app module loads and set `FRONTEND_ORIGIN` on the API to the frontend’s exact origin.

## Manage the portfolio

- Press **Ctrl+Shift+Ñ** to sign in. Once signed in, the shortcut toggles between editing and the visitor’s gallery view. Use **Sign out** in the header to end the session.
- Choose **Add Artwork**, provide a title, description, category, date and a JPEG, PNG or WebP image. The complete upload request can be up to 40 MiB. The title determines the permanent URL slug. Equivalent slugs return HTTP 409.
- Use the optional project field to group pieces. Open an artwork to edit its metadata or move it to another project. The detail view links related pieces and opens the original image in fullscreen.
- In **Resume**, use **Upload New PDF** to replace the downloadable file. The complete PDF upload request can be up to 10 MiB. The résumé text on the page is maintained in `frontend/index.html`.

## Maintenance

Run these commands from `backend/`.

```sh
go test ./...
go vet ./...
```

New uploads include intrinsic image dimensions. To fill missing dimensions on older artwork, use the same Firestore and Cloudinary configuration as the API and run the following command. It updates only width and height, skips complete records and reports failed artwork IDs for retry.

```sh
go run ./cmd/backfill-dimensions
```

The [component diagram](docs/component_diagram.md), [upload sequence](docs/sequence_diagram.md) and [data model](docs/data_model_diagram.md) describe the running application.
