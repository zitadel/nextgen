import { useEffect, useState } from "react";

import { api } from "@/api/zitadel";

/** A database region a project can be created in. */
export type Region = Readonly<{ name: string; primary: boolean }>;

/**
 * The server's database regions, the primary one first: empty until they
 * are read, on a server whose database has no regions, and when the read
 * fails, which leaves the setup command as it is without a region.
 */
export function useRegions(): readonly Region[] {
  const [regions, setRegions] = useState<readonly Region[]>([]);
  useEffect(() => {
    let live = true;
    api
      .listRegions()
      .then((answer) => {
        if (live) {
          setRegions(answer.regions);
        }
      })
      .catch(() => {
        // No regions: setup creates the project as it always has.
      });
    return () => {
      live = false;
    };
  }, []);
  return regions;
}
