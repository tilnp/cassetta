import { useMutation } from "@tanstack/react-query";

import { ApiError, NetworkError } from "./errors";

// useDownloadBackup lets the browser download a backup (GET /api/backup): its size isn't known before, so it goes to a
// file as it comes, never through the page's memory. A download can't tell the page why it was refused, so a HEAD
// asks first, which answers as the download would.
export function useDownloadBackup() {
  return useMutation({
    mutationFn: async () => {
      let response: Response;
      try {
        response = await fetch(new URL("/api/backup", window.location.origin), {
          method: "HEAD",
          credentials: "same-origin",
        });
      } catch {
        throw new NetworkError();
      }
      if (!response.ok) throw new ApiError(response.status, undefined, undefined);
      const link = document.createElement("a");
      link.href = "/api/backup";
      link.download = ""; // the server names the file
      link.click();
    },
  });
}
