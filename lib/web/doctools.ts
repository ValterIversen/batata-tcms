// docTools são os botões de formatação do editor da documentação, na ordem da barra.
export const docTools = ['heading', 'bold', 'italic', 'list', 'numbered', 'task', 'quote', 'code', 'table', 'link'];

export interface EditorLabels {
  text: string;
  write: string;
  preview: string;
  toolbar: string;
  image: string;
  page: string;
  uploading: string;
  uploadFailed: string;
  // tools traz o nome de cada botão.
  tools: Record<string, string>;
}
