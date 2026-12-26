import type { Schemas } from "../../../api/client";
import type { Cards } from "../Collage";
import { MainCard } from "./MainCard";

// cardsOf are the cards of an answer (GET /api/rewind/{period}): one the server left out, for want of data or because it isn't
// for this viewer, isn't there (ADR-0033, ADR-0034).
export function cardsOf(rewind: Schemas["Rewind"]): Cards {
  return {
    main: () => <MainCard main={rewind.main} title="In numbers" />,
  };
}
