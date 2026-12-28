import { CopyButton } from './client/copy.tsx';
import { FieldError, Form, type FormAction } from './client/form.tsx';
import { ColorInput, FileField } from './client/inputs.tsx';
import { TagField } from './client/tags.tsx';
import { IconArrowLeft, IconCheck, IconCopy } from './icons.tsx';
import { Link } from './link.tsx';
import { deleteAttachment } from '@/app/attachments/actions.ts';
import {
  can, fileExt, isImage, isRuleTag, isVideo, moduleTags,
  type Access, type Attachment, type Profile, type TagSuggestion, type TestAccount,
} from '@/lib/domain/index.ts';
import { maxFileSize } from '@/lib/files.ts';
import { defaultLocale, supportedLocales } from '@/lib/i18n/index.ts';
import { humanSize } from '@/lib/web/format.ts';
import type { Secret } from '@/lib/web/oneshot.ts';
import { t } from '@/lib/web/page.ts';
import { attachmentUrl } from '@/lib/web/urls.ts';

const localeNames: Record<string, string> = { 'pt-BR': 'Português (Brasil)', en: 'English' };

// LocaleSelect lista os idiomas da interface.
export const LocaleSelect = ({ selected = defaultLocale }: { selected?: string }) => (
  <select id="locale" name="locale" className="input" defaultValue={selected}>
    {supportedLocales.map((locale) => <option key={locale} value={locale}>{localeNames[locale] ?? locale}</option>)}
  </select>
);

// ProfileSelect lista os perfis que a pessoa pode ter no projeto.
export const ProfileSelect = ({ id, className = '', profiles, selected }: {
  id?: string; className?: string; profiles: Profile[]; selected?: number;
}) => (
  <select id={id} name="profile_id" className={`input ${className}`} aria-label={t('profiles.one')} defaultValue={selected}>
    {profiles.map((profile) => <option key={profile.id} value={profile.id}>{profile.name}</option>)}
  </select>
);

// ProfileBadge mostra o perfil da pessoa no projeto, com destaque para quem o gerencia.
export const ProfileBadge = ({ access }: { access: Access }) => (
  <span className={`badge ${can(access, 'project.manage') ? 'bg-brand/15 text-brand-text' : 'bg-accent/15 text-accent-text'}`}>
    {access.isRoot ? t('role.root') : access.profile.name}
  </span>
);

const Copy = ({ value, className }: { value: string; className: string }) => (
  <CopyButton value={value} label={t('common.copy')} icon={<IconCopy />} done={<IconCheck />} className={className} />
);

// TempPasswordCard mostra a senha temporária uma única vez, com botão de copiar, já que
// ela não será exibida de novo.
export const TempPasswordCard = ({ secret: { label, value } }: { secret: Secret }) => (
  <div className="card mb-5 border-accent/40 bg-accent/5 p-4">
    <p className="text-sm font-medium">{t('users.temp_password')} · {label}</p>
    <p className="mt-0.5 text-xs text-muted">{t('users.temp_password_hint')}</p>
    <div className="mt-3 flex items-center gap-2">
      <code className="flex-1 rounded-lg border border-line bg-surface px-3 py-2 font-mono text-sm">{value}</code>
      <Copy value={value} className="btn-secondary btn-sm" />
    </div>
  </div>
);

// BackLink volta para a listagem anterior.
export const BackLink = ({ href, label }: { href: string; label: string }) => (
  <Link href={href} className="mb-4 inline-flex items-center gap-1.5 text-sm text-muted hover:text-body">
    <IconArrowLeft />
    {label}
  </Link>
);

// AttachmentList mostra as evidências: imagem em miniatura, vídeo com player e o resto
// como link.
export function AttachmentList({ attachments, canDelete }: { attachments: Attachment[]; canDelete: boolean }) {
  if (attachments.length === 0) return null;
  return (
    <ul className="mt-3 flex flex-wrap gap-3">
      {attachments.map((attachment) => {
        const url = attachmentUrl(attachment.id);
        const video = isVideo(attachment);
        return (
          <li key={attachment.id} className={video ? 'w-80 max-w-full' : 'w-40'}>
            {video && <video src={url} controls preload="metadata" className="border-line w-full rounded-lg border bg-black" />}
            <a href={url} target="_blank" className="block">
              {isImage(attachment) ? (
                <img src={url} alt={attachment.filename} loading="lazy" className="border-line h-24 w-full rounded-lg border object-cover" />
              ) : !video && (
                <div className="border-line flex h-24 items-center justify-center rounded-lg border bg-surface-2 font-mono text-sm text-muted uppercase">
                  {/^\.(.{1,5})$/.exec(fileExt(attachment.filename))?.[1] ?? '…'}
                </div>
              )}
              <p className="mt-1 truncate text-xs">{attachment.filename}</p>
              <p className="text-xs text-muted">{humanSize(attachment.size)}</p>
            </a>
            {canDelete && (
              <Form action={deleteAttachment.bind(null, attachment.id)} className="mt-1">
                <button type="submit" className="btn-danger btn-sm">{t('common.delete')}</button>
              </Form>
            )}
          </li>
        );
      })}
    </ul>
  );
}

// AttachForm envia uma evidência por vez, na hora.
export const AttachForm = ({ action }: { action: FormAction }) => (
  <Form action={action} className="mt-3 flex flex-wrap items-end gap-2">
    <FileInput name="file" required />
    <button type="submit" className="btn-secondary">{t('exec.attach')}</button>
  </Form>
);

export const FileInput = (props: { name: string; multiple?: boolean; required?: boolean }) => (
  <FileField {...props} id={props.name} aria-label={t('exec.attach')} max={maxFileSize} tooLarge={t('err.attachment_too_large')} />
);

// ColorField é um campo de cor, com o nome em cima.
export const ColorField = ({ name, label, value }: { name: string; label: string; value: string }) => (
  <div>
    <label className="mb-1.5 block text-xs font-medium text-muted" htmlFor={name}>{label}</label>
    <ColorInput name={name} value={value} />
    <FieldError field={name} />
  </div>
);

// VersionInput sugere as versões já usadas no projeto, para "3.2" e "v3.2" não virarem
// duas nos relatórios.
export const VersionInput = ({ id, value, versions, className = 'input' }: {
  id: string; value?: string; versions: string[]; className?: string;
}) => (
  <>
    <input
      id={id} name={id} type="text" className={className} defaultValue={value} list={`${id}-options`} placeholder="3.2.0"
      autoComplete="off"
    />
    <datalist id={`${id}-options`}>
      {versions.map((version) => <option key={version} value={version} />)}
    </datalist>
  </>
);

// TagInput sugere as tags do registro do projeto enquanto a pessoa digita.
export const TagInput = ({ id = 'tags', value = '', placeholder, suggestions, className }: {
  id?: string; value?: string; placeholder?: string; suggestions: TagSuggestion[]; className?: string;
}) => (
  <TagField
    id={id} value={value} placeholder={placeholder} suggestions={suggestions} {...(className && { className })}
    labels={{ list: t('tags.suggestions'), fresh: t('tags.new_hint', '{tag}') }}
  />
);

// tagOptions são as tags de um filtro. As de regra ficam de fora, porque são muitas, menos
// quando foi por uma delas que a pessoa chegou à lista.
export const tagOptions = (tags: string[], selected = '') =>
  [...moduleTags(tags), ...(isRuleTag(selected) ? [selected] : [])].map((tag) => <option key={tag} value={tag}>{tag}</option>);

// TagBadges mostra as tags, que identificam o módulo.
export const TagBadges = ({ tags }: { tags: string[] }) =>
  tags.map((tag) => <span key={tag} className="badge bg-brand/10 text-brand-text">{tag}</span>);

// Copyable é um valor que a pessoa vai colar em outro lugar. Onde o navegador não deixa
// copiar por um botão, um clique já seleciona o texto todo.
export const Copyable = ({ value }: { value: string }) => (
  <span className="inline-flex max-w-full items-center gap-1.5">
    <code className="select-all break-all rounded bg-surface-3 px-1.5 py-0.5 font-mono text-xs">{value}</code>
    <Copy value={value} className="text-muted hover:text-body" />
  </span>
);

// CaseAccounts mostra as contas de teste do caso, prontas para entrar.
export const CaseAccounts = ({ accounts }: { accounts: TestAccount[] }) => accounts.length > 0 && (
  <div className="flex flex-wrap gap-3">
    {accounts.map((account) => (
      <div key={account.id} className="border-line min-w-56 flex-1 rounded-lg border p-3 text-sm">
        <p className="font-medium">
          {account.name}
          {account.environment && <span className="badge ml-1 bg-surface-3 font-normal text-muted">{account.environment}</span>}
        </p>
        <AccountCredentials account={account} />
      </div>
    ))}
  </div>
);

export const AccountCredentials = ({ account }: { account: TestAccount }) => (
  <>
    <dl className="mt-2 grid grid-cols-[auto_1fr] items-center gap-x-3 gap-y-1.5">
      <dt className="text-xs text-muted">{t('accounts.login')}</dt>
      <dd className="min-w-0"><Copyable value={account.login} /></dd>
      {account.password && (
        <>
          <dt className="text-xs text-muted">{t('accounts.password')}</dt>
          <dd className="min-w-0"><Copyable value={account.password} /></dd>
        </>
      )}
    </dl>
    {account.notes && <p className="mt-2 whitespace-pre-wrap text-xs text-muted">{account.notes}</p>}
  </>
);

// ViaBadge marca o que veio pela API, com o nome do token usado.
export const ViaBadge = ({ via }: { via: string }) => via && (
  <span className="badge bg-surface-3 text-muted" title={t('common.via_hint')}>{t('common.via', via)}</span>
);

// CopyBlock mostra um texto de várias linhas para copiar inteiro.
export const CopyBlock = ({ text }: { text: string }) => (
  <div className="relative mt-3">
    <pre className="max-h-72 overflow-auto rounded-lg bg-surface-2 p-3 pr-24 text-xs whitespace-pre-wrap">
      <code className="select-all">{text}</code>
    </pre>
    <CopyButton
      value={text} label={t('common.copy')} icon={t('common.copy')} done={t('common.copied')}
      className="btn-secondary btn-sm absolute top-2 right-2"
    />
  </div>
);
