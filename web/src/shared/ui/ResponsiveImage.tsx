import { createResponsiveImage } from "@fpl/responsive-image";
import { imageVariants } from "@fpl/responsive-image/workshop-variants";
import { programAsset } from "@platform/programAsset";

export const ResponsiveImage = createResponsiveImage({
  base: import.meta.env.BASE_URL,
  programAsset,
  // Template originals ship with this application; legacy thumbnail paths do not.
  variants: Object.fromEntries(
    Object.entries(imageVariants).filter(
      ([source]) => !source.startsWith("/presentation-templates/"),
    ),
  ),
});
