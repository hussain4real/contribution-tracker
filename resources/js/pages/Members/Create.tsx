import { Form, Link } from '@inertiajs/react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Button,
    buttonClasses,
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
    Input,
    Label,
    PageHeader,
    Select,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

interface CategoryOption {
    value: number;
    label: string;
    amount: number;
}

interface RoleOption {
    value: string;
    label: string;
}

interface MembersCreateProps {
    categories: CategoryOption[];
    roles: RoleOption[];
}

export default function MembersCreate({ categories, roles }: MembersCreateProps) {
    const { family, branches = [] } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    return (
        <AppLayout title="Add Member">
            <PageHeader
                title="Add Member"
                description="Create a member account and assign their contribution category and role."
                backHref={routes.family.members.index(slug)}
                backLabel="Back to members"
            />

            <div className="max-w-2xl">
                {categories.length === 0 && (
                    <Alert variant="warning" title="No contribution categories configured" className="mb-5">
                        Create at least one contribution category in{' '}
                        <Link href={routes.family.settings.edit(slug)} className="font-medium underline">
                            Family Settings
                        </Link>{' '}
                        before adding a member.
                    </Alert>
                )}

                <Card>
                    <CardHeader>
                        <CardTitle>Member Details</CardTitle>
                        <CardDescription>
                            The member will be asked to update their password after first signing in.
                        </CardDescription>
                    </CardHeader>

                    <Form action={routes.family.members.store(slug)} method="post">
                        {({ errors, processing }) => (
                            <>
                                <CardContent className="space-y-5">
                                    {errors.member && <Alert variant="destructive">{errors.member}</Alert>}

                                    <div className="space-y-1.5">
                                        <Label htmlFor="name" required>
                                            Full name
                                        </Label>
                                        <Input
                                            id="name"
                                            name="name"
                                            type="text"
                                            required
                                            autoComplete="name"
                                            placeholder="e.g. Amina Bello"
                                            invalid={Boolean(errors.name)}
                                        />
                                        <InputError message={errors.name} />
                                    </div>

                                    <div className="space-y-1.5">
                                        <Label htmlFor="email" required>
                                            Email address
                                        </Label>
                                        <Input
                                            id="email"
                                            name="email"
                                            type="email"
                                            required
                                            autoComplete="email"
                                            placeholder="amina@example.com"
                                            invalid={Boolean(errors.email)}
                                        />
                                        <InputError message={errors.email} />
                                    </div>

                                    <div className="grid gap-4 sm:grid-cols-2">
                                        <div className="space-y-1.5">
                                            <Label htmlFor="password" required>
                                                Temporary password
                                            </Label>
                                            <Input
                                                id="password"
                                                name="password"
                                                type="password"
                                                required
                                                minLength={8}
                                                autoComplete="new-password"
                                                invalid={Boolean(errors.password)}
                                            />
                                            <InputError message={errors.password} />
                                        </div>

                                        <div className="space-y-1.5">
                                            <Label htmlFor="password_confirmation" required>
                                                Confirm password
                                            </Label>
                                            <Input
                                                id="password_confirmation"
                                                name="password_confirmation"
                                                type="password"
                                                required
                                                minLength={8}
                                                autoComplete="new-password"
                                                invalid={Boolean(errors.password_confirmation)}
                                            />
                                            <InputError message={errors.password_confirmation} />
                                        </div>
                                    </div>

                                    <div className="grid gap-4 sm:grid-cols-2">
                                        <div className="space-y-1.5">
                                            <Label htmlFor="family_category_id" required>
                                                Contribution category
                                            </Label>
                                            <Select
                                                id="family_category_id"
                                                name="family_category_id"
                                                required
                                                defaultValue={categories[0] ? String(categories[0].value) : ''}
                                                invalid={Boolean(errors.family_category_id)}
                                            >
                                                <option value="" disabled>
                                                    Select a category
                                                </option>
                                                {categories.map((cat) => (
                                                    <option key={cat.value} value={String(cat.value)}>
                                                        {cat.label} ({formatCurrency(cat.amount, currency)}/mo)
                                                    </option>
                                                ))}
                                            </Select>
                                            <InputError message={errors.family_category_id} />
                                        </div>

                                        <div className="space-y-1.5">
                                            <Label htmlFor="role" required>
                                                Role
                                            </Label>
                                            <Select
                                                id="role"
                                                name="role"
                                                required
                                                defaultValue="member"
                                                invalid={Boolean(errors.role)}
                                            >
                                                {roles.map((role) => (
                                                    <option key={role.value} value={role.value}>
                                                        {role.label}
                                                    </option>
                                                ))}
                                            </Select>
                                            <InputError message={errors.role} />
                                        </div>
                                    </div>

                                    {family?.branches_enabled && branches.length > 0 && (
                                        <div className="space-y-1.5">
                                            <Label htmlFor="branch_id">Primary branch</Label>
                                            <Select
                                                id="branch_id"
                                                name="branch_id"
                                                defaultValue={String(
                                                    branches.find((b) => b.is_head_office)?.id ?? branches[0].id,
                                                )}
                                                invalid={Boolean(errors.branch_id)}
                                            >
                                                {branches.map((branch) => (
                                                    <option key={branch.id} value={String(branch.id)}>
                                                        {branch.name}
                                                    </option>
                                                ))}
                                            </Select>
                                            <InputError message={errors.branch_id} />
                                        </div>
                                    )}
                                </CardContent>

                                <CardFooter className="justify-end">
                                    <Link
                                        href={routes.family.members.index(slug)}
                                        className={buttonClasses({ variant: 'outline' })}
                                    >
                                        Cancel
                                    </Link>
                                    <Button type="submit" loading={processing} disabled={categories.length === 0}>
                                        Create member
                                    </Button>
                                </CardFooter>
                            </>
                        )}
                    </Form>
                </Card>
            </div>
        </AppLayout>
    );
}
