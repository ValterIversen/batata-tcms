import { Link } from '@/components/link.tsx';
import {
  can, caseKey, countCovered, percent, ruleStatement, suggestedTag,
  type CaseRef, type Project, type RuleCoverage,
} from '@/lib/domain/index.ts';
import { ruleUrl, type DocsFrame } from '@/lib/web/docsframe.ts';
import { plural, t } from '@/lib/web/page.ts';
import { caseUrl, docUrl, projectUrl, withQuery } from '@/lib/web/urls.ts';

// RulesMeter diz quantas regras têm caso de teste, em número e em barra.
export function RulesMeter({ rules }: { rules: RuleCoverage[] }) {
  const covered = countCovered(rules);
  return (
    <div>
      <p className="text-xs text-muted">{t('rules.covered', covered, rules.length)}</p>
      <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-surface-3" aria-hidden="true">
        <div className="bg-accent h-full" style={{ width: `${percent(covered, rules.length)}%` }} />
      </div>
    </div>
  );
}

// RuleList lista as regras de uma página. Antes delas vem o que impede a conta de
// funcionar: a página sem tag ou com códigos repetidos em outra.
export function RuleList({ frame: { project, access }, rules }: { frame: DocsFrame; rules: RuleCoverage[] }) {
  const shared = rules.find((rule) => rule.shared);
  const problem = !suggestedTag(rules[0]) ? t('rules.no_tag') : shared && t('rules.shared', suggestedTag(shared));
  return (
    <>
      {problem && (
        <p className="my-2 rounded-lg bg-surface-2 px-3.5 py-2.5 text-sm">
          {problem}{' '}
          {can(access, 'docs.write') && (
            <Link href={docUrl(project.id, rules[0].page.id, 'edit')} className="text-brand-text hover:underline">{t('docs.edit')}</Link>
          )}
        </p>
      )}
      <ul className="divide-line divide-y">
        {rules.map((rule) => (
          <li key={rule.id} className="flex flex-wrap items-baseline gap-x-3 gap-y-1.5 py-2.5 text-sm">
            <a href={ruleUrl(project.id, rule)} className="w-14 shrink-0 font-mono text-xs font-semibold hover:underline">{rule.code}</a>
            <p className="line-clamp-2 min-w-0 flex-1 basis-60">{ruleStatement(rule)}</p>
            <div className="flex flex-wrap items-center gap-1.5 text-xs">
              {rule.openBugs > 0 && (
                <Link
                  href={withQuery(projectUrl(project.id, 'bugs'), { tag: suggestedTag(rule) })}
                  className="badge bg-danger/10 text-danger hover:underline"
                >
                  {plural('count.open_bugs', rule.openBugs)}
                </Link>
              )}
              {rule.cases.length > 0 ? <RuleCases project={project} cases={rule.cases} tag={suggestedTag(rule)} /> : (
                <>
                  <span className="badge bg-brand/15 text-brand-text">{t('rules.no_case')}</span>
                  {suggestedTag(rule) && can(access, 'cases.manage') && (
                    <Link
                      href={withQuery(projectUrl(project.id, 'cases/new'), { tags: suggestedTag(rule) })}
                      className="font-medium text-brand-text hover:underline"
                    >
                      {t('rules.new_case')}
                      <span className="sr-only">: {rule.code}</span>
                    </Link>
                  )}
                </>
              )}
            </div>
          </li>
        ))}
      </ul>
    </>
  );
}

// maxRuleCases é quantos casos aparecem ao lado de uma regra.
const maxRuleCases = 4;

// RuleCases são os casos de uma regra, cada um a um clique.
export const RuleCases = ({ project, cases, tag }: { project: Project; cases: CaseRef[]; tag: string }) => (
  <span className="flex flex-wrap items-center gap-1.5 text-xs">
    {cases.slice(0, maxRuleCases).map(({ id, seq, title }) => (
      <Link key={id} href={caseUrl(project.id, id)} className="badge bg-surface-3 font-mono text-muted hover:text-body" title={title}>
        {caseKey(project.key, seq)}
      </Link>
    ))}
    {cases.length > maxRuleCases && (
      <Link href={withQuery(projectUrl(project.id, 'cases'), { tag })} className="text-muted hover:text-body hover:underline">
        {t('rules.more_cases', cases.length - maxRuleCases)}
      </Link>
    )}
  </span>
);

// CitedRules mostra o texto das regras que um caso ou um bug cita, para quem testa não
// precisar abrir a página.
export const CitedRules = ({ projectId, rules }: { projectId: number; rules: RuleCoverage[] }) => rules.length > 0 && (
  <ul className="mt-2 space-y-1 text-sm">
    {rules.map((rule) => (
      <li key={`${rule.page.id}:${rule.id}`} className="flex items-baseline gap-2">
        <a
          href={ruleUrl(projectId, rule)} title={rule.page.title}
          className="shrink-0 font-mono text-xs font-semibold text-brand-text hover:underline"
        >
          {rule.code}
        </a>
        <span className="line-clamp-2 text-muted">{ruleStatement(rule)}</span>
      </li>
    ))}
  </ul>
);
