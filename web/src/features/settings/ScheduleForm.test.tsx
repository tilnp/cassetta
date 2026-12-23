import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { problem, settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { ScheduleForm } from "./ScheduleForm";

describe("ScheduleForm", () => {
  it("shows the stored schedule", () => {
    renderAt(
      "/settings",
      <ScheduleForm settings={settings({ syncSchedule: { enabled: true, intervalHours: 12 } })} />,
    );
    expect(screen.getByRole("checkbox", { name: "Sync on a schedule" })).toBeChecked();
    expect(screen.getByRole("combobox", { name: "Every" })).toHaveValue("12");
  });

  it("saves a new schedule", async () => {
    let body: unknown;
    server.use(
      http.put("/api/settings/sync-schedule", async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(body as Record<string, unknown>);
      }),
    );
    renderAt("/settings", <ScheduleForm settings={settings()} />);
    await userEvent.selectOptions(screen.getByRole("combobox", { name: "Every" }), "24");
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(await screen.findByText("Schedule saved.")).toBeInTheDocument();
    expect(body).toEqual({ enabled: true, intervalHours: 24 });
  });

  it("turns scheduled syncs off", async () => {
    let body: unknown;
    server.use(
      http.put("/api/settings/sync-schedule", async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(body as Record<string, unknown>);
      }),
    );
    renderAt("/settings", <ScheduleForm settings={settings()} />);
    await userEvent.click(screen.getByRole("checkbox", { name: "Sync on a schedule" }));
    expect(screen.getByRole("combobox", { name: "Every" })).toBeDisabled();
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    await screen.findByText("Schedule saved.");
    expect(body).toEqual({ enabled: false, intervalHours: 6 });
  });

  it("stops saying saved once a choice changes again", async () => {
    server.use(
      http.put("/api/settings/sync-schedule", async ({ request }) =>
        HttpResponse.json((await request.json()) as Record<string, unknown>),
      ),
    );
    renderAt("/settings", <ScheduleForm settings={settings()} />);
    const button = screen.getByRole("button", { name: "Save schedule" });
    await userEvent.click(button);
    await screen.findByText("Schedule saved.");
    await userEvent.selectOptions(screen.getByRole("combobox", { name: "Every" }), "24");
    expect(screen.queryByText("Schedule saved.")).toBeNull();
    await userEvent.click(button);
    await screen.findByText("Schedule saved.");
    await userEvent.click(screen.getByRole("checkbox", { name: "Sync on a schedule" }));
    expect(screen.queryByText("Schedule saved.")).toBeNull();
  });

  it("doesn't say saved when a choice changed while the save was on its way", async () => {
    let release: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      release = r;
    });
    server.use(
      http.put("/api/settings/sync-schedule", async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        await held;
        return HttpResponse.json(body);
      }),
    );
    renderAt("/settings", <ScheduleForm settings={settings()} />);
    const button = screen.getByRole("button", { name: "Save schedule" });
    await userEvent.click(button);
    await userEvent.selectOptions(screen.getByRole("combobox", { name: "Every" }), "24");
    release();
    await waitFor(() => {
      expect(button).toBeEnabled();
    });
    expect(screen.queryByText("Schedule saved.")).toBeNull();
  });

  it("shows the field error of a 400", async () => {
    server.use(
      http.put("/api/settings/sync-schedule", () =>
        problem(400, {}, { errors: [{ path: "/intervalHours", rule: "enum" }] }),
      ),
    );
    renderAt("/settings", <ScheduleForm settings={settings()} />);
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    await screen.findByText("Choose one of the listed intervals.");
    expect(screen.getByRole("combobox", { name: "Every" })).toHaveAttribute("aria-invalid", "true");
  });

  it("shows another failure with its request id", async () => {
    server.use(http.put("/api/settings/sync-schedule", () => problem(500)));
    renderAt("/settings", <ScheduleForm settings={settings()} />, "admin");
    await userEvent.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
  });

  it("is disabled while the settings load", () => {
    renderAt("/settings", <ScheduleForm />);
    expect(screen.getByRole("button", { name: "Save schedule" })).toBeDisabled();
  });
});
