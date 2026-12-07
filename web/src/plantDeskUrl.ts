/** Where Plant Desk is deployed, without a trailing slash; empty when it is not deployed yet. */
export const PLANT_DESK_URL: string = (
  (import.meta.env.VITE_PLANT_DESK_URL as string | undefined) ?? ""
).replace(/\/+$/, "");
