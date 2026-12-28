import { allowedPermissions, suitePaths, type Access, type TestAccount } from '../domain/index.ts';
import {
  accessFor, bugAssignees, listCaseTypes, listProjects, listSuitesFlat, listTags, listTestAccounts, listTestPlans, listVersions,
} from '../service/index.ts';
import { json, link, projectOf, type Handler } from './router.ts';

// me confirma qual usuário o token representa, útil para o pipeline validar a
// configuração.
export const me: Handler = ({ user }) => json({ id: user.id, name: user.name, email: user.email, root: user.isRoot });

// profileOf é o perfil de quem pediu e o que ele deixa fazer. O Root não tem um: ele
// pode tudo.
const profileOf = (access: Access) => ({
  profile: access.isRoot ? 'Root' : access.profile.name, permissions: allowedPermissions(access),
});

// list traz os projetos que o token enxerga.
export const list: Handler = ({ app, user }) => json({
  projects: listProjects(app, user).map(({ project, access }) => ({
    key: project.key, name: project.name, description: project.description, ...profileOf(access),
  })),
});

// overview devolve de uma vez o que quem chega de fora precisa para se situar.
export const overview: Handler = (context) => {
  const { app, user } = context;
  const project = projectOf(context);
  const tree = listSuitesFlat(app, user, project.id);
  const paths = suitePaths(tree.map((node) => node.suite));
  return json({
    key: project.key,
    name: project.name,
    description: project.description,
    url: link(context, `/projects/${project.id}`),
    ...profileOf(accessFor(app, user, project.id)),
    suites: tree.map((node) => ({ path: paths.get(node.suite.id), cases: node.caseCount })),
    // O registro inteiro, e não só as tags dos casos: o agente deve reaproveitar os
    // nomes que os bugs e a documentação já usam.
    tags: listTags(app, user, project.id),
    case_types: listCaseTypes(app, true).map((type) => type.name),
    versions: listVersions(app, user, project.id),
    people: bugAssignees(app, user, project.id).map((person) => person.name),
    plans: listTestPlans(app, user, project.id, true).map((plan) => ({ name: plan.name, description: plan.description, cases: plan.itemCount })),
  });
};

// accounts devolve as contas de teste com as senhas, para o agente entrar no sistema
// testado.
export const accounts: Handler = (context) =>
  json({ accounts: listTestAccounts(context.app, context.user, projectOf(context).id).map(accountJson) });

export const accountJson = ({ name, login, password, environment, notes }: TestAccount) => ({ name, login, password, environment, notes });
