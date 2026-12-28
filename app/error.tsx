'use client';

import { useEffect, useState } from 'react';

const texts = {
  'pt-BR': { title: 'Erro interno', text: 'Algo deu errado do nosso lado.', home: 'Início' },
  en: { title: 'Internal error', text: 'Something went wrong on our side.', home: 'Home' },
};

// ErrorScreen aparece quando uma tela quebra. Ela roda no navegador, onde as traduções
// do servidor não chegam.
export default function ErrorScreen({ error }: { error: Error }) {
  const [text, setText] = useState(texts['pt-BR']);
  useEffect(() => {
    console.error(error);
    if (document.documentElement.lang === 'en') setText(texts.en);
  }, [error]);
  return (
    <main className="mx-auto flex min-h-screen w-full max-w-lg flex-col justify-center px-4 py-10">
      <div className="card p-8 text-center">
        <p className="text-4xl font-semibold text-muted">500</p>
        <p className="mt-3 font-medium">{text.title}</p>
        <p className="mt-1 text-sm text-muted">{text.text}</p>
        <a href="/" className="btn-primary mt-6">{text.home}</a>
      </div>
    </main>
  );
}
