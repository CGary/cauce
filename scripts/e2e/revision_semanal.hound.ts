// Prueba end-to-end en navegador de la página «Revisión semanal» (revision_semanal), con sitehound.
// Corre contra un stack AISLADO y con datos inventados (ver scripts/e2e/README.md):
//
//   hound script run --file scripts/e2e/revision_semanal.hound.ts \
//     --url http://localhost:<vite>/revision_semanal/semana \
//     --arg api=http://127.0.0.1:<servidor> --arg cli=<wrapper de cauce-cli> --json --no-input
//
// Args:
//   api            origen del servidor aislado (se lee P1 directo para comparar con la página)
//   cli            ejecutable que corre cauce-cli contra ese servidor con --json (config/token desechables)
//   strict_layout  "1" convierte el aviso de palabras cortadas a 375 px en un check que falla
//
// La semana actual tiene que venir sembrada (revision_semanal_seed.py browser <tz>): disparos, una alarma
// que pide atención, reuniones que se pisan y nota en la semana anterior. Escribe notas nuevas en la semana
// actual del servidor aislado. Capturas: en ctx.outDir (carpeta privada de sitehound), nunca en el repo.
import { execFileSync } from "node:child_process";

const TIMEOUT = 15000;

type Resumen = {
  semana: string;
  desde: string;
  hasta: string;
  en_curso: boolean;
  alarmas: {
    disparos: number;
    hecho: number;
    ignoradas: number;
    sin_respuesta: number;
    pospuestas: number;
    mediana_segundos: number | null;
    por_alarma: { alarma_id: string; titulo: string | null; disparos: number; hecho: number; ignoradas: number; atencion: boolean }[];
  };
  reuniones: { cantidad: number; minutos: number; solapes: number; por_dia: { fecha: string; cantidad: number; minutos: number }[] };
  anterior: { disparos: number; ignoradas: number; reuniones_cantidad: number; reuniones_minutos: number };
  nota: { texto: string } | null;
  nota_anterior: { semana: string; texto: string } | null;
};

function addDays(date: string, n: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

// «45 s», «1 min 7,5 s», «—» → segundos (o null)
function parseSegundos(text: string): number | null {
  const t = text.trim();
  if (t === "—") return null;
  const m = /^(?:(\d+) min)?\s*(?:([\d.,]+) s)?$/.exec(t);
  if (!m || (!m[1] && !m[2])) return NaN;
  return Number(m[1] ?? 0) * 60 + Number((m[2] ?? "0").replace(".", "").replace(",", "."));
}

// «2 h 45 min», «30 min», «2 h» → minutos
function parseMinutos(text: string): number {
  const m = /^(?:(\d+) h)?\s*(?:(\d+) min)?$/.exec(text.trim());
  if (!m || (!m[1] && !m[2])) return NaN;
  return Number(m[1] ?? 0) * 60 + Number(m[2] ?? 0);
}

export default {
  name: "revision-semanal-e2e",
  async run(ctx: any) {
    const page = ctx.page;
    page.setDefaultTimeout(TIMEOUT);
    const arg = (key: string): string => {
      const value = ctx.args[key];
      if (typeof value !== "string" || value === "") throw new Error(`Missing --arg ${key}=<value> (see the header of this script).`);
      return value;
    };
    const api = arg("api").replace(/\/$/, "");
    const cli = arg("cli");
    const strictLayout = ctx.args.strict_layout === "1";
    const check = (name: string, ok: boolean, detail?: unknown) =>
      ctx.check(name, ok, ok ? undefined : typeof detail === "string" ? detail : JSON.stringify(detail));
    const runCli = (...args: string[]): any => {
      try {
        return JSON.parse(execFileSync(cli, args, { encoding: "utf8", timeout: 20000 }));
      } catch (err: any) {
        const out = err?.stdout ? String(err.stdout) : "";
        try {
          return JSON.parse(out);
        } catch {
          return { ok: false, error: { message: String(err?.message ?? err).slice(0, 300) } };
        }
      }
    };
    const shows = (loc: any, timeout = TIMEOUT) => loc.waitFor({ state: "visible", timeout }).then(() => true, () => false);
    const pageUrl = () => new URL(page.url());
    const base = new URL(ctx.url);
    base.search = "";

    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(base.href, { waitUntil: "load" });
    const tz: string = await page.evaluate(() => Intl.DateTimeFormat().resolvedOptions().timeZone);
    const p1 = async (semana?: string): Promise<Resumen> => {
      const q = new URLSearchParams({ tz });
      if (semana) q.set("semana", semana);
      const res = await fetch(`${api}/api/projections/revision_semanal/resumen_semana?${q}`);
      if (!res.ok) throw new Error(`P1 from the API answered ${res.status}`);
      return (await res.json()) as Resumen;
    };
    const exp = await p1();
    const prevMonday = addDays(exp.semana, -7);
    const expPrev = await p1(prevMonday);
    ctx.log?.(`browser tz ${tz}, current week ${exp.semana}`);

    check(
      "seed: current week has rings, a flagged alarm, overlapping meetings and a previous-week note",
      exp.alarmas.disparos > 0 && exp.alarmas.por_alarma.some((a) => a.atencion) && exp.reuniones.solapes > 0 && exp.nota_anterior !== null,
      { disparos: exp.alarmas.disparos, solapes: exp.reuniones.solapes, nota_anterior: exp.nota_anterior },
    );

    const alarmasList = page.getByRole("list", { name: "Resumen de alarmas" });
    const reunionesList = page.getByRole("list", { name: "Resumen de reuniones" });
    const stats = async (list: any): Promise<Record<string, { value: string; hint: string }>> =>
      list.evaluate((el: Element) =>
        Object.fromEntries(
          [...el.children].map((li) => {
            const spans = [...li.querySelectorAll("span")].map((s) => (s.textContent ?? "").trim());
            return [spans[0], { value: spans[1] ?? "", hint: spans[2] ?? "" }];
          }),
        ),
      );
    const anteriorDe = (hint: string) => Number(/Semana anterior: (\d+)/.exec(hint)?.[1] ?? NaN);
    const rango = page.getByRole("navigation", { name: "Semanas" }).locator("p span").first();
    const btnAnterior = page.getByRole("button", { name: "Semana anterior" });
    const btnSiguiente = page.getByRole("button", { name: "Semana siguiente" });
    const btnActual = page.getByRole("button", { name: "Esta semana" });

    // ---- 1. Los números de la página son los de la API ----
    await shows(page.getByRole("heading", { name: "Por alarma" }));
    const a = await stats(alarmasList);
    const got1 = {
      disparos: Number(a["Sonaron"]?.value),
      hecho: Number(a["Hecho"]?.value),
      ignoradas: Number(a["Ignoradas"]?.value),
      sin_respuesta: Number(a["Sin respuesta"]?.value),
      pospuestas: Number(a["Pospuestas"]?.value),
      mediana_segundos: parseSegundos(a["Respuesta (mediana)"]?.value ?? ""),
      anterior_disparos: anteriorDe(a["Sonaron"]?.hint ?? ""),
      anterior_ignoradas: anteriorDe(a["Ignoradas"]?.hint ?? ""),
    };
    const want1 = {
      disparos: exp.alarmas.disparos,
      hecho: exp.alarmas.hecho,
      ignoradas: exp.alarmas.ignoradas,
      sin_respuesta: exp.alarmas.sin_respuesta,
      pospuestas: exp.alarmas.pospuestas,
      mediana_segundos: exp.alarmas.mediana_segundos,
      anterior_disparos: exp.anterior.disparos,
      anterior_ignoradas: exp.anterior.ignoradas,
    };
    check("1a: alarm counters and median match the API", JSON.stringify(got1) === JSON.stringify(want1), { page: got1, api: want1 });

    const r = await stats(reunionesList);
    const gotR = {
      cantidad: Number(r["Reuniones"]?.value),
      minutos: parseMinutos(r["Tiempo"]?.value ?? ""),
      solapes: Number(r["Se pisan"]?.value),
      anterior_cantidad: anteriorDe(r["Reuniones"]?.hint ?? ""),
    };
    const wantR = {
      cantidad: exp.reuniones.cantidad,
      minutos: exp.reuniones.minutos,
      solapes: exp.reuniones.solapes,
      anterior_cantidad: exp.anterior.reuniones_cantidad,
    };
    check("1b: meetings, minutes and overlaps match the API", JSON.stringify(gotR) === JSON.stringify(wantR), { page: gotR, api: wantR });

    const dias: number[] = await page
      .getByRole("list", { name: "Reuniones por día" })
      .evaluate((el: Element) => [...el.children].map((li) => Number(/: (\d+) reuni/.exec(li.getAttribute("aria-label") ?? "")?.[1] ?? NaN)));
    const wantDias = exp.reuniones.por_dia.map((d) => d.cantidad);
    check("1c: the 7 per-day bars match por_dia", JSON.stringify(dias) === JSON.stringify(wantDias), { page: dias, api: wantDias });

    const filas: { titulo: string; nums: number[]; atencion: boolean; chip: boolean }[] = await page
      .getByRole("table", { name: "Alarmas de la semana" })
      .evaluate((t: HTMLTableElement) =>
        [...t.tBodies[0]!.rows].map((tr) => ({
          titulo: (tr.cells[0]?.querySelector("span")?.textContent ?? "").trim(),
          nums: [2, 3, 4].map((i) => Number((tr.cells[i]?.textContent ?? "").trim())),
          atencion: tr.dataset.atencion === "true",
          chip: (tr.cells[0]?.textContent ?? "").includes("Pide atención"),
        })),
      );
    const wantFilas = exp.alarmas.por_alarma.map((x) => ({
      titulo: x.titulo ?? `Sin título (${x.alarma_id})`,
      nums: [x.disparos, x.hecho, x.ignoradas],
      atencion: x.atencion,
      chip: x.atencion,
    }));
    check("1d: per-alarm rows (order, counts) match and the flagged alarm is marked", JSON.stringify(filas) === JSON.stringify(wantFilas), {
      page: filas,
      api: wantFilas,
    });

    // ---- 2. Navegación de semanas ----
    check("2a: on the current week «Semana siguiente» and «Esta semana» are disabled", (await btnSiguiente.isDisabled()) && (await btnActual.isDisabled()));
    const rangoActual = (await rango.textContent())?.trim();
    await btnAnterior.click();
    const urlPrev = await page.waitForURL((u: URL) => u.searchParams.get("semana") === prevMonday, { timeout: TIMEOUT }).then(
      () => true,
      () => false,
    );
    check(`2b: «Semana anterior» puts ?semana=${prevMonday} in the URL`, urlPrev, page.url());
    const prevOk = await page
      .waitForFunction(
        (n: number) => {
          const li = document.querySelector('[aria-label="Resumen de alarmas"] > *');
          return li?.querySelectorAll("span")[1]?.textContent?.trim() === String(n) && !document.querySelector("[aria-busy=true]");
        },
        expPrev.alarmas.disparos,
        { timeout: TIMEOUT },
      )
      .then(() => true, () => false);
    const aPrev = await stats(alarmasList);
    const rPrev = await stats(reunionesList);
    const gotPrev = [Number(aPrev["Sonaron"]?.value), Number(aPrev["Ignoradas"]?.value), Number(rPrev["Reuniones"]?.value), parseMinutos(rPrev["Tiempo"]?.value ?? "")];
    const wantPrev = [expPrev.alarmas.disparos, expPrev.alarmas.ignoradas, expPrev.reuniones.cantidad, expPrev.reuniones.minutos];
    check("2c: the previous week shows its own numbers from the API", prevOk && JSON.stringify(gotPrev) === JSON.stringify(wantPrev), { page: gotPrev, api: wantPrev });
    check("2d: the week range changes and «Semana siguiente» is enabled on a closed week", (await rango.textContent())?.trim() !== rangoActual && (await btnSiguiente.isEnabled()));
    await btnSiguiente.click();
    const backOk = await page.waitForURL((u: URL) => u.searchParams.get("semana") === exp.semana, { timeout: TIMEOUT }).then(() => true, () => false);
    await page.waitForFunction(() => !document.querySelector("[aria-busy=true]"), null, { timeout: TIMEOUT }).catch(() => {});
    await page.waitForTimeout(300);
    check(
      `2e: «Semana siguiente» returns to ${exp.semana} (URL, range) and is disabled again`,
      backOk && (await rango.textContent())?.trim() === rangoActual && (await btnSiguiente.isDisabled()),
      { url: page.url(), rango: await rango.textContent() },
    );
    // Un día cualquiera en la URL se lleva a su lunes (lo hace el servidor).
    await page.goto(`${base.href}?semana=${addDays(prevMonday, 3)}`, { waitUntil: "load" });
    await shows(page.getByRole("heading", { name: "Alarmas" }));
    await page.waitForTimeout(300);
    const aMid = await stats(alarmasList);
    check("2f: a mid-week date in the URL shows that week (moved to its Monday)", Number(aMid["Sonaron"]?.value) === expPrev.alarmas.disparos, aMid["Sonaron"]);

    // ---- 3. Nota anterior; web → servidor → CLI ----
    await page.goto(base.href, { waitUntil: "load" });
    await shows(page.getByRole("heading", { name: "Por alarma" }));
    const quote = (await page.locator("section[aria-labelledby=nota-anterior] blockquote").textContent().catch(() => null))?.trim();
    check("3a: last week's note is shown", quote === exp.nota_anterior?.texto, { page: quote, api: exp.nota_anterior?.texto });

    const textarea = page.getByRole("textbox", { name: "Intención para la semana que viene" });
    const notaWeb = `Intención e2e desde la web ${Date.now()}: dormir antes de las 23.`;
    await textarea.fill(notaWeb);
    const counter = await page.getByText(`${notaWeb.length} / 2000`).isVisible().catch(() => false);
    check("3b: the character counter follows the text", counter);
    await page.getByRole("button", { name: "Guardar revisión" }).click();
    check("3c: saving shows «Revisión guardada.»", await shows(page.getByRole("status").filter({ hasText: "Revisión guardada." })));
    await page.reload({ waitUntil: "load" });
    await shows(textarea);
    await page.waitForFunction(() => document.querySelector("textarea")?.value !== "", null, { timeout: TIMEOUT }).catch(() => {});
    check("3d: the saved note survives a reload", (await textarea.inputValue()) === notaWeb, await textarea.inputValue());
    check("3e: the form says the week was reviewed", await page.getByText(/Revisada el .*Guardar otra vez la reemplaza/).isVisible().catch(() => false));
    const fromCli = runCli("revision", "semana", "--semana", exp.semana);
    check("3f: cauce-cli revision semana --json returns the note written in the web", fromCli?.ok === true && fromCli?.data?.nota?.texto === notaWeb, fromCli?.data?.nota ?? fromCli?.error);

    // ---- 4. CLI → servidor → web ----
    const notaCli = `Intención e2e desde la CLI ${Date.now()}: una caminata al día.`;
    const sent = runCli("revision", "registrar", "--semana", exp.semana, "--nota", notaCli, "--apply");
    check("4a: cauce-cli revision registrar --apply is accepted and warns it replaces the web note", sent?.ok === true && (sent?.warnings ?? []).some((w: string) => w.includes("replaces")), sent?.warnings ?? sent?.error);
    await page.reload({ waitUntil: "load" });
    await shows(textarea);
    await page.waitForFunction((t: string) => document.querySelector("textarea")?.value === t, notaCli, { timeout: TIMEOUT }).catch(() => {});
    check("4b: the note written with the CLI appears in the page after reload", (await textarea.inputValue()) === notaCli, await textarea.inputValue());

    // ---- 5. Estado de error con la API caída, y recuperación ----
    // El script no puede parar el servidor: se simula cortando las llamadas a la API en el navegador.
    await page.route("**/api/projections/**", (route: any) => route.abort("connectionrefused"));
    await page.reload({ waitUntil: "load" });
    const errOk = await shows(page.getByRole("alert").filter({ hasText: "No se pudo cargar" }), 45000);
    check("5a: the error state appears when the API is unreachable", errOk);
    await page.unroute("**/api/projections/**");
    await page.getByRole("button", { name: "Reintentar" }).click().catch(() => {});
    const recovered = await shows(page.getByRole("heading", { name: "Por alarma" }), 30000);
    const errGone = (await page.getByRole("alert").filter({ hasText: "No se pudo cargar" }).count()) === 0;
    check("5b: «Reintentar» recovers once the API answers again", recovered && errGone);

    // ---- 6. Ancho de teléfono ----
    const desktopShot = `${ctx.outDir}/desktop-1280.png`;
    await page.screenshot({ path: desktopShot, fullPage: true });
    await page.setViewportSize({ width: 375, height: 812 });
    await page.reload({ waitUntil: "load" });
    await shows(page.getByRole("heading", { name: "Por alarma" }));
    await page.waitForTimeout(300);
    const layout = await page.evaluate(() => {
      const vw = document.documentElement.clientWidth;
      const scrollW = document.documentElement.scrollWidth;
      const cut: string[] = [];
      for (const el of document.querySelectorAll("main *")) {
        const he = el as HTMLElement;
        const rect = he.getBoundingClientRect();
        if (rect.width <= 1 || rect.height <= 1) continue; // ocultos y sr-only
        if (rect.right > vw + 1 || rect.left < -1) cut.push(`${he.tagName.toLowerCase()} "${(he.textContent ?? "").trim().slice(0, 30)}" outside viewport`);
        const style = getComputedStyle(he);
        if (style.overflowX !== "visible" && he.scrollWidth > he.clientWidth + 1) cut.push(`${he.tagName.toLowerCase()} "${(he.textContent ?? "").trim().slice(0, 30)}" scrolls/clips horizontally`);
      }
      // Palabras partidas entre líneas en botones y cifras (p. ej. «siguient-e»).
      const broken: string[] = [];
      for (const el of document.querySelectorAll("main button, main [role=listitem] span")) {
        const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
        for (let n = walker.nextNode(); n; n = walker.nextNode()) {
          const text = n.textContent ?? "";
          for (const m of text.matchAll(/\S{2,}/g)) {
            const range = document.createRange();
            range.setStart(n, m.index!);
            range.setEnd(n, m.index! + m[0].length);
            const tops = new Set([...range.getClientRects()].map((r) => Math.round(r.top)));
            if (tops.size > 1) broken.push(m[0]);
          }
        }
      }
      return { vw, scrollW, cut: cut.slice(0, 10), broken };
    });
    check("6a: no horizontal scroll at 375 px", layout.scrollW <= layout.vw, `scrollWidth ${layout.scrollW} > ${layout.vw}`);
    check("6b: no element sticks out of the viewport or clips horizontally at 375 px", layout.cut.length === 0, layout.cut);
    if (strictLayout) check("6c: no word is split across lines at 375 px", layout.broken.length === 0, layout.broken);
    else if (layout.broken.length) ctx.log?.(`WARN words split across lines at 375 px: ${layout.broken.join(", ")}`);
    const phoneShot = `${ctx.outDir}/phone-375.png`;
    await page.screenshot({ path: phoneShot, fullPage: true });

    return {
      summary: `Revisión semanal e2e on week ${exp.semana} (${tz})`,
      data: { semana: exp.semana, tz, desktopShot, phoneShot, wordsSplitAt375: layout.broken },
    };
  },
};
