import { Form, Link } from '@inertiajs/react';
import { InputError } from '@/components/InputError';
import {
    Button,
    buttonClasses,
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
    Checkbox,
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

interface MembersEditProps {
    member: {
        id: number;
        name: string;
        email: string;
        role: string;
        category: string | null;
        family_category_id: number | null;
    };
    categories: CategoryOption[];
    roles: RoleOption[];
}

export default function MembersEdit({ member, categories, roles }: MembersEditProps) {
    const { family, auth } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const isSelfAdmin = auth.user?.id === member.id && member.role === 'admin';

    return (
        <AppLayout title={`Edit ${member.name}`}>
            <PageHeader
                title={`Edit ${member.name}`}
                description={member.email}
                backHref={routes.family.members.show(slug, member.id)}
                backLabel="Back to member"
            />

            <div className="max-w-2xl">
                <Card>
                    <CardHeader>
                        <CardTitle>Membership Settings</CardTitle>
                        <CardDescription>
                            Changes to a member&apos;s contribution category apply from next month unless applied
                            immediately.
                        </CardDescription>
                    </CardHeader>

                    <Form action={routes.family.members.update(slug, member.id)} method="put">
                        {({ errors, processing }) => (
                            <>
                                <CardContent className="space-y-5">
                                    <div className="space-y-1.5">
                                        <Label htmlFor="display_name" required>
                                            Display name
                                        </Label>
                                        <Input
                                            id="display_name"
                                            name="display_name"
                                            type="text"
                                            required
                                            defaultValue={member.name}
                                            invalid={Boolean(errors.display_name || errors.name)}
                                        />
                                        <InputError message={errors.display_name || errors.name} />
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
                                                defaultValue={
                                                    member.family_category_id ? String(member.family_category_id) : ''
                                                }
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
                                                defaultValue={member.role}
                                                disabled={isSelfAdmin}
                                                invalid={Boolean(errors.role)}
                                            >
                                                {roles.map((role) => (
                                                    <option key={role.value} value={role.value}>
                                                        {role.label}
                                                    </option>
                                                ))}
                                            </Select>
                                            {isSelfAdmin && (
                                                <>
                                                    <input type="hidden" name="role" value={member.role} />
                                                    <p className="text-xs text-muted-foreground">
                                                        You cannot remove your own admin role.
                                                    </p>
                                                </>
                                            )}
                                            <InputError message={errors.role} />
                                        </div>
                                    </div>

                                    <div className="rounded-md border border-border/70 bg-muted/30 p-3.5">
                                        <Checkbox
                                            id="effective_immediately"
                                            name="effective_immediately"
                                            value="1"
                                            label="Apply category change immediately"
                                            description="When checked, updates this member's current month contribution category rather than waiting until the next billing cycle."
                                        />
                                    </div>
                                </CardContent>

                                <CardFooter className="justify-end">
                                    <Link
                                        href={routes.family.members.show(slug, member.id)}
                                        className={buttonClasses({ variant: 'outline' })}
                                    >
                                        Cancel
                                    </Link>
                                    <Button type="submit" loading={processing}>
                                        Save changes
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
