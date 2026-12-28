import { redirect } from 'next/navigation';

import { UserForm } from '@/app/users/shared.tsx';
import { getUser } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => {
  // Os próprios dados ficam em Minha conta, que sabe pedir a senha para trocar o e-mail.
  if (id('userId') === user.id) redirect('/account');
  return <UserForm user={getUser(app, user, id('userId'))} />;
}, { root: true });
