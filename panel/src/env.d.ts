/** page.js: what makes the public page live, here and at its address. */
declare var formPage: (
  root: ParentNode,
  how: {
    /** Sends the answers and gives the page that says what became of them. */
    send(answers: FormData): Promise<{ html: string; done: boolean }>;
    pick(max: number): Promise<{ id: string; name: string; size: number; type: string }[]>;
  }
) => { send(): Promise<void> };
