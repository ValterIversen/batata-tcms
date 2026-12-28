import { UserForm } from '@/app/users/shared.tsx';
import { listProfiles } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';

export default page(({ app }) => <UserForm profiles={listProfiles(app)} />, { root: true });
