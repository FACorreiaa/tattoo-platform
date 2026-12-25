import type { APIRequestContext, Page } from "@playwright/test";
import { expect } from "@playwright/test";

// Test images for the studio page, and the studio's posts made from them through the API, as the
// console would. There is no image library here: the browser draws each JPEG on a canvas, and Node
// splices in an Exif block when the image must carry an orientation.

/** How the image is drawn: its stored pixels, before any Exif orientation is applied. */
interface Drawing {
  width: number;
  height: number;
  /** Hue of the background, 0 to 359, so tiles tell apart in screenshots. */
  hue: number;
  /** Printed large in the middle. */
  label: string;
}

const STUDIO_HEADER = "X-Tp-Tenant";
/** JPEG markers FFE0 (APP0, JFIF) and FFE1 (APP1, Exif), in decimal: the formatter and the linter disagree on hex case. */
const APP0 = 65_504;
const APP1 = 65_505;
const JPEG_QUALITY = 0.82;
/** Variants are made by a background job; on a small image it takes well under a second. */
const READY_MS = 15_000;

/** A JPEG of `drawing`, made by the browser behind `page`. */
async function drawJpeg(page: Page, drawing: Drawing): Promise<Buffer> {
  const dataUrl = await page.evaluate(
    ({ width, height, hue, label, quality }) => {
      const canvas = document.createElement("canvas");
      canvas.width = width;
      canvas.height = height;
      const context = canvas.getContext("2d");
      if (context === null) {
        throw new Error("no 2d canvas");
      }
      const gradient = context.createLinearGradient(0, 0, width, height);
      gradient.addColorStop(0, `hsl(${hue} 30% 22%)`);
      gradient.addColorStop(1, `hsl(${(hue + 40) % 360} 35% 48%)`);
      context.fillStyle = gradient;
      context.fillRect(0, 0, width, height);
      context.strokeStyle = `hsl(${hue} 20% 88%)`;
      context.lineWidth = Math.max(2, width / 120);
      context.beginPath();
      context.arc(width / 2, height / 2, Math.min(width, height) / 3, 0, Math.PI * 2);
      context.stroke();
      // An arrow pointing up in the stored pixels shows which way the image was turned.
      context.beginPath();
      context.moveTo(width / 2, height * 0.12);
      context.lineTo(width / 2 - width / 20, height * 0.24);
      context.lineTo(width / 2 + width / 20, height * 0.24);
      context.closePath();
      context.fillStyle = `hsl(${hue} 20% 88%)`;
      context.fill();
      context.font = `${Math.round(Math.min(width, height) / 5)}px serif`;
      context.textAlign = "center";
      context.textBaseline = "middle";
      context.fillText(label, width / 2, height / 2);
      return canvas.toDataURL("image/jpeg", quality);
    },
    { ...drawing, quality: JPEG_QUALITY },
  );
  return Buffer.from(dataUrl.slice(dataUrl.indexOf(",") + 1), "base64");
}

/**
 * An Exif APP1 segment holding only an orientation (1 to 8): "Exif\0\0", then a little-endian TIFF
 * header, one IFD with one SHORT entry (tag 0x0112), and no next IFD.
 */
function exifOrientation(orientation: number): Buffer {
  const tiff = Buffer.alloc(26);
  tiff.write("II", 0, "latin1");
  tiff.writeUInt16LE(42, 2);
  tiff.writeUInt32LE(8, 4);
  tiff.writeUInt16LE(1, 8);
  tiff.writeUInt16LE(0x01_12, 10);
  tiff.writeUInt16LE(3, 12);
  tiff.writeUInt32LE(1, 14);
  tiff.writeUInt16LE(orientation, 18);
  tiff.writeUInt32LE(0, 22);
  const body = Buffer.concat([Buffer.from("Exif\0\0", "latin1"), tiff]);
  const header = Buffer.alloc(4);
  header.writeUInt16BE(APP1, 0);
  header.writeUInt16BE(body.length + 2, 2);
  return Buffer.concat([header, body]);
}

/** `jpeg` with an Exif orientation, placed after the JFIF APP0 segment the browser writes. */
function withOrientation(jpeg: Buffer, orientation: number): Buffer {
  let at = 2;
  if (jpeg.readUInt16BE(at) === APP0) {
    at += 2 + jpeg.readUInt16BE(at + 2);
  }
  return Buffer.concat([jpeg.subarray(0, at), exifOrientation(orientation), jpeg.subarray(at)]);
}

/**
 * A landscape photo: 480 × 360. `portraitJpeg` is a phone photo taken upright: 480 × 320 pixels stored
 * sideways with Exif orientation 6, so it shows 320 × 480 only if the orientation is applied.
 */
function landscapeJpeg(page: Page, hue: number, label: string): Promise<Buffer> {
  return drawJpeg(page, { width: 480, height: 360, hue, label });
}

async function portraitJpeg(page: Page, hue: number, label: string): Promise<Buffer> {
  const ROTATE_90_CW = 6;
  return withOrientation(await drawJpeg(page, { width: 480, height: 320, hue, label }), ROTATE_90_CW);
}

/** A photo of exactly this shape, 900 wide. */
function photoOf(page: Page, height: number, hue: number): Promise<Buffer> {
  return drawJpeg(page, { width: 900, height, hue, label: "" });
}

/** A wide cover for the hero: 1600 × 1000. */
function coverJpeg(page: Page): Promise<Buffer> {
  return drawJpeg(page, { width: 1600, height: 1000, hue: 18, label: "" });
}

/** A square logo: 320 × 320. */
function logoJpeg(page: Page): Promise<Buffer> {
  return drawJpeg(page, { width: 320, height: 320, hue: 30, label: "T" });
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

async function json(
  response: Awaited<ReturnType<APIRequestContext["get"]>>,
  what: string,
): Promise<Record<string, unknown>> {
  const body: unknown = await response.json().catch(() => undefined);
  if (!response.ok() || !isRecord(body)) {
    throw new Error(`${what} answered ${response.status()}: ${JSON.stringify(body)}`);
  }
  return body;
}

/** The signed-in studio, through the API as its owner: the requests carry the session and `X-Tp-Tenant`. */
interface Studio {
  request: APIRequestContext;
  headers: Record<string, string>;
}

/** The studio the signed-in user is acting for, from `GET /me`. */
async function signedInStudio(request: APIRequestContext): Promise<Studio> {
  const me = await json(await request.get("/api/me"), "GET /me");
  const id = me["activeTenantId"];
  if (typeof id !== "string") {
    throw new TypeError("the signed-in user has no active studio");
  }
  return { request, headers: { [STUDIO_HEADER]: id } };
}

/** Uploads `jpeg` as a media of `kind` and waits until its variants are ready. Returns its id. */
async function uploadImage(studio: Studio, kind: "post" | "logo" | "cover", jpeg: Buffer): Promise<string> {
  const { request, headers } = studio;
  const upload = await json(
    await request.post("/api/media/uploads", {
      headers,
      data: { kind, contentType: "image/jpeg", bytes: jpeg.length },
    }),
    "POST /media/uploads",
  );
  const { mediaId, uploadUrl, uploadHeaders } = upload;
  if (typeof mediaId !== "string" || typeof uploadUrl !== "string" || !isRecord(uploadHeaders)) {
    throw new TypeError("POST /media/uploads answered without an upload");
  }
  const put = await request.put(uploadUrl, {
    headers: Object.fromEntries(Object.entries(uploadHeaders).map(([name, value]) => [name, String(value)])),
    data: jpeg,
  });
  if (!put.ok()) {
    throw new Error(`the upload PUT answered ${put.status()}`);
  }
  await json(await request.post(`/api/media/${mediaId}/complete`, { headers }), "POST /media/{id}/complete");
  const state = async (): Promise<unknown> => {
    const media = await json(await request.get(`/api/media/${mediaId}`), "GET /media/{id}");
    return media["state"];
  };
  await expect
    .poll(state, { timeout: READY_MS, intervals: [100, 200, 400], message: `media ${mediaId}` })
    .toBe("ready");
  return mediaId;
}

interface NewPost {
  title?: string;
  caption: string;
  credit?: string;
  /** The post's style tags: ids of active post-group values of the studio, at most ten. */
  styleIds?: string[];
  /** `photoStyleId` is the photo's Tipo: a value of the studio's photo group. */
  images: { jpeg: Buffer; alt?: string; photoStyleId?: string }[];
}

/** Uploads a post's images and publishes it. Returns the post's id. */
async function publishPost(studio: Studio, post: NewPost): Promise<string> {
  const media = [];
  for (const image of post.images) {
    // oxlint-disable-next-line no-await-in-loop -- the media queue works one image at a time anyway
    const mediaId = await uploadImage(studio, "post", image.jpeg);
    const { jpeg: _jpeg, ...fields } = image;
    media.push({ mediaId, ...fields });
  }
  const { images: _images, ...rest } = post;
  const created = await json(
    await studio.request.post("/api/posts", { headers: studio.headers, data: { ...rest, media, publish: true } }),
    "POST /posts",
  );
  if (typeof created["id"] !== "string") {
    throw new TypeError("POST /posts answered without an id");
  }
  return created["id"];
}

/** Deletes every post of the signed-in studio, so a run starts from the same gallery. */
async function deleteAllPosts(studio: Studio): Promise<void> {
  const list = await json(await studio.request.get("/api/posts"), "GET /posts");
  const items = Array.isArray(list["items"]) ? list["items"] : [];
  for (const item of items) {
    const id = isRecord(item) ? item["id"] : undefined;
    if (typeof id === "string") {
      // oxlint-disable-next-line no-await-in-loop -- a handful of posts, deleted in order
      const response = await studio.request.delete(`/api/posts/${id}`, { headers: studio.headers });
      if (!response.ok()) {
        throw new Error(`DELETE /posts/${id} answered ${response.status()}`);
      }
    }
  }
}

interface ProfileInput {
  bio: string;
  links: { kind: "instagram" | "tiktok" | "website" | "email"; value: string }[];
  coverMediaId?: string;
  logoMediaId?: string;
}

/** Replaces the signed-in studio's public profile. */
async function setProfile(studio: Studio, profile: ProfileInput): Promise<void> {
  await json(
    await studio.request.put("/api/studio/profile", { headers: studio.headers, data: profile }),
    "PUT /studio/profile",
  );
}

export type { NewPost, Studio };
export {
  coverJpeg,
  deleteAllPosts,
  landscapeJpeg,
  logoJpeg,
  photoOf,
  portraitJpeg,
  publishPost,
  setProfile,
  signedInStudio,
  uploadImage,
};
