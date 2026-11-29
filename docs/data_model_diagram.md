# Data Model Diagram 
This diagram illustrates the core entities of the project, detailing the specific attributes required for each one

```mermaid
erDiagram
    ARTWORK {
        string id "PK"
        string title "Required"
        string slug "Required"
        string description "Required"
        string category "Required"
        string project "Optional"
        string image_url "Required"
        int width "Required"
        int height "Required"
        string cloudinary_id "Required"
        timestamp createdAt "Required"
        string artwork_date "Required"
    }

    RESUME {
        string url "Raw PDF delivery URL"
        string public_id "Present on new uploads"
    }
```

**ARTWORK**
Composed of the essential text fields to display the art. A category field is included to allow grouping artworks by projects or types in the future.

- **slug**: URL-friendly version of the title, used for clean, shareable routing and SEO.
- **project**: Optional field to group related artworks (e.g., "Suamox Team") so they can be browsed together in a carousel modal.
- **image_url**: Required to render the specific image in the frontend gallery.
- **width & height**: Required to calculate the image's aspect-ratio on the frontend, preventing Layout Shifts (flickering) during the initial masonry load.
- **cloudinary_id**: Crucial for triggering physical file deletion via the Cloudinary API, keeping the storage clean and avoiding orphaned files.
- **createdAt**: Timestamp of when the artwork was uploaded it will serve for reference purposes.
- **artwork_date**: Serves as metadata and will be used for sorting the gallery chronologically.

**RESUME**
The `config/resume` document identifies the current downloadable PDF. Older documents can contain just the URL. The résumé text itself lives in the frontend.

New artwork writes also create an `artwork_slugs` document keyed by the SHA-256 hash of the canonical slug. Its `id` field identifies the owning artwork.
