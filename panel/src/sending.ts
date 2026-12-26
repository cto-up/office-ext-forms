import type { Office, Tried } from "./service";

/** How the public page sends its answers and takes files inside Office. */
export function sending(app: Office, id: string, test: boolean) {
  const picked = new Set<string>();
  return {
    send(body: FormData): Promise<Tried> {
      const answers: Record<string, string[]> = {};
      for (const [name, value] of body) (answers[name] ??= []).push(String(value));
      const files = Object.values(answers).flat().filter((v) => picked.has(v));
      return app.run<Tried>("ctoup_forms_send", {
        id,
        answers: JSON.stringify(answers),
        ...(test ? { test } : {}),
        ...(files.length ? { files } : {}),
      });
    },
    async pick(max: number) {
      const files = await app.pickFiles({ max }).catch(() => []);
      for (const f of files) picked.add(f.id);
      return files;
    },
  };
}
