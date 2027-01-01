export const pictureKinds = ["image/png", "image/jpeg", "image/webp"];

const longestSide = 256;

export async function smallPicture(file: File): Promise<string | undefined> {
  if (!pictureKinds.includes(file.type)) {
    return undefined;
  }
  let picture: ImageBitmap;
  try {
    picture = await createImageBitmap(file);
  } catch {
    return undefined;
  }
  const scale = Math.min(
    1,
    longestSide / Math.max(picture.width, picture.height),
  );
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(picture.width * scale));
  canvas.height = Math.max(1, Math.round(picture.height * scale));
  const pen = canvas.getContext("2d");
  if (!pen) {
    return undefined;
  }
  pen.imageSmoothingQuality = "high";
  pen.drawImage(picture, 0, 0, canvas.width, canvas.height);
  picture.close();
  return canvas.toDataURL("image/png").split(",")[1];
}
