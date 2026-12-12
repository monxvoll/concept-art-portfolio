# Deployment

The gallery runs on Cloudflare Pages and the API on a free Render web service. An external monitor requests the API every few minutes so the service does not spin down.

```
Browser ──► Cloudflare Pages   frontend/ (static, no build step)
   │
   ├──► Render              Go API: https://concept-art-portfolio-api.onrender.com/api
   │       ├──► Firestore         artwork and résumé metadata
   │       ├──► Firebase Auth     verifies the administrator's ID token
   │       └──► Cloudinary        stores uploaded images and the résumé PDF
   ├──► Cloudinary CDN      loads images directly
   └──► Firebase Auth       administrator sign-in

Uptime monitor ──► GET https://concept-art-portfolio-api.onrender.com/healthz every 5–10 minutes
```

## Limits to keep in mind

- Render grants 750 free instance hours per workspace each month. That covers one service running all month, so keep this as the only free web service in the workspace.
- A free Render service spins down after 15 minutes without inbound traffic. The uptime monitor prevents this.
- Cloudinary's Free plan accepts images up to 10 MB and 25 megapixels. The API and the upload form reject files over 10 MiB.
- CORS allows exactly one origin (`FRONTEND_ORIGIN`). Cloudflare Pages preview deployments use other hostnames, so they can show the gallery but cannot reach the API.

## 1. Render (API)

1. Push the repository to GitHub, including `render.yaml`.
2. In the Render Dashboard, choose **New > Blueprint** and select the repository. Render reads [render.yaml](../render.yaml) and asks for the values marked `sync: false`.
   - `ADMIN_UID`: the administrator's Firebase Authentication UID.
   - `CLOUDINARY_URL`: `cloudinary://<api-key>:<api-secret>@<cloud-name>`.
   - `FRONTEND_ORIGIN`: the exact Pages origin, with no trailing slash, for example `https://concept-art-portfolio.pages.dev`. If you do not know it yet, enter that value and correct it after step 2.
3. Open the service, go to **Environment > Secret Files** and add a file named `firebase-service-account.json` with the contents of the service account key. Render mounts it at `/etc/secrets/firebase-service-account.json`, which `GOOGLE_APPLICATION_CREDENTIALS` already points to.
4. Deploy. When the service is live, open `https://<service>.onrender.com/api/artworks` and confirm it returns JSON.
5. If Render assigned a different URL (it adds a suffix when the name is taken), update `productionApiUrl` in [defaultApiUrl.js](../frontend/js/defaultApiUrl.js) and the monitor URL.

The Go toolchain version comes from `backend/go.mod`. Pick a region closer to your Firestore location by changing `region` in `render.yaml` before the first deploy. Render cannot move an existing service to another region.

## 2. Cloudflare (frontend)

Cloudflare's dashboard deploys Git-connected static sites through **Workers & Pages** using Workers Static Assets, configured by [wrangler.jsonc](../wrangler.jsonc) (`assets.directory: "./frontend"`, with no Worker script, so static requests remain free and unlimited).

1. In the Cloudflare Dashboard, go to **Workers & Pages > Create application > From Git repository > Continue with GitHub** and select the repository.
2. Keep the defaults:
   - Project name: `concept-art-portfolio`
   - Build command: leave empty
   - Deploy command: `npx wrangler deploy`
3. Click **Deploy**.
4. To attach a custom domain, open the project and go to **Settings > Domains & Routes > Add > Custom domain**.
5. Make sure `FRONTEND_ORIGIN` on Render matches the exact production origin (for example `https://dfcponguta.art`, with no trailing slash), and choose **Save, rebuild, and deploy** on Render if you changed it.

On Pages, `js/defaultApiUrl.js` points the gallery to the Render API. When the Go server hosts the gallery instead, it replaces that module with `/api`.

## 3. Firebase Authentication

In the Firebase Console, open **Authentication > Settings > Authorized domains** and add the Pages hostname (for example `concept-art-portfolio.pages.dev`) and any custom domain. Without this, administrator sign-in fails on the published site.

## 4. Uptime monitor

Create a free monitor that requests `https://<service>.onrender.com/healthz` at an interval shorter than 15 minutes. Use `/healthz`, not `/api/artworks`, so keep-alive checks do not read Firestore or transfer the HTML index.

- [cron-job.org](https://cron-job.org): create a cron job with the URL and an interval of every 10 minutes.
- [UptimeRobot](https://uptimerobot.com): create an HTTP(s) monitor with a 5-minute interval. It also emails you when the API is down.

Avoid scheduled GitHub Actions for this. Their runs can start late enough for the service to spin down.

## 5. Custom domain (optional)

1. Add the domain to the Pages project under **Custom domains**.
2. Set `FRONTEND_ORIGIN` on Render to the new origin, for example `https://www.example.com`.
3. Add the domain to Firebase's authorized domains.

The API can keep its `onrender.com` URL.
