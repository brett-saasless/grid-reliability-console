import { createContext } from "react";

/** Whether the Start here strip is hidden; pages below Shell read it. */
export const GuideContext = createContext<{ hidden: boolean }>({ hidden: true });
