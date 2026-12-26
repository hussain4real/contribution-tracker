import { Link, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';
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
    Checkbox,
    Input,
    Label,
    PageHeader,
} from '@/components/ui';
import { PlatformLayout } from '@/layouts/PlatformLayout';
import { routes } from '@/lib/routes';

interface PlanItem {
    id: number;
    name: string;
    slug: string;
    price: number;
    formatted_price: string;
    max_members: number | null;
    paystack_plan_code: string | null;
    features: string[];
    feature_labels: string[];
    is_active: boolean;
    sort_order: number;
    families_count: number;
    plan_overrides_count: number;
    is_assigned: boolean;
}

interface PlansFormProps {
    plan: PlanItem | null;
    featureLabels: Record<string, string>;
    isEditing: boolean;
}

interface PlanFormState {
    name: string;
    slug: string;
    price: string;
    max_members: string;
    paystack_plan_code: string;
    sort_order: string;
    is_active: boolean;
    features: string[];
}

function slugify(value: string): string {
    return value
        .toLowerCase()
        .trim()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-+|-+$/g, '');
}

export default function PlansForm({ plan, featureLabels, isEditing }: PlansFormProps) {
    const [slugTouched, setSlugTouched] = useState(Boolean(plan?.slug));

    const sortedFeatures = Object.entries(featureLabels).sort((a, b) => a[1].localeCompare(b[1]));

    const form = useForm<PlanFormState>({
        name: plan?.name ?? '',
        slug: plan?.slug ?? '',
        price: plan ? String(plan.price) : '0',
        max_members: plan?.max_members !== null && plan?.max_members !== undefined ? String(plan.max_members) : '',
        paystack_plan_code: plan?.paystack_plan_code ?? '',
        sort_order: plan ? String(plan.sort_order) : '0',
        is_active: plan?.is_active ?? true,
        features: plan?.features ? [...plan.features] : [],
    });

    const handleNameChange = (value: string) => {
        form.setData((prev) => ({
            ...prev,
            name: value,
            slug: !isEditing && !slugTouched ? slugify(value) : prev.slug,
        }));
    };

    const toggleFeature = (key: string) => {
        form.setData((prev) => {
            const exists = prev.features.includes(key);
            return {
                ...prev,
                features: exists ? prev.features.filter((f) => f !== key) : [...prev.features, key],
            };
        });
    };

    const selectAllFeatures = () => {
        form.setData(
            'features',
            sortedFeatures.map(([key]) => key),
        );
    };

    const clearAllFeatures = () => {
        form.setData('features', []);
    };

    const handleSubmit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => {
            const parsedPrice = Number.parseInt(data.price, 10);
            const parsedSort = Number.parseInt(data.sort_order, 10);
            const trimmedMax = data.max_members.trim();
            const parsedMax = trimmedMax === '' ? null : Number.parseInt(trimmedMax, 10);
            const trimmedCode = data.paystack_plan_code.trim();

            return {
                name: data.name.trim(),
                slug: data.slug.trim(),
                price: Number.isFinite(parsedPrice) ? parsedPrice : 0,
                max_members: parsedMax !== null && Number.isFinite(parsedMax) ? parsedMax : null,
                paystack_plan_code: trimmedCode === '' ? null : trimmedCode,
                sort_order: Number.isFinite(parsedSort) ? parsedSort : 0,
                is_active: data.is_active,
                features: data.features,
            };
        });

        if (isEditing && plan) {
            form.put(routes.platform.plans.update(plan.id), { preserveScroll: true });
        } else {
            form.post(routes.platform.plans.store(), { preserveScroll: true });
        }
    };

    const title = isEditing && plan ? `Edit ${plan.name}` : 'Create Plan';

    return (
        <PlatformLayout title={title}>
            <PageHeader
                backHref={routes.platform.plans.index()}
                backLabel="Back to plans"
                title={title}
                description={
                    isEditing
                        ? 'Update pricing, limits, Paystack code, and enabled features for this plan.'
                        : 'Configure a new subscription tier and select the features it unlocks.'
                }
            />

            {isEditing && plan?.is_assigned && (
                <Alert variant="info" title="Plan is currently assigned" className="mb-6">
                    <p>
                        {plan.families_count.toLocaleString()} families and {plan.plan_overrides_count.toLocaleString()}{' '}
                        overrides reference this plan. Feature and limit changes take effect for them right away.
                    </p>
                </Alert>
            )}

            <form onSubmit={handleSubmit} className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle>Plan Details</CardTitle>
                        <CardDescription>Identity, pricing in NGN, and workspace member limits.</CardDescription>
                    </CardHeader>
                    <CardContent className="grid grid-cols-1 gap-5 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="plan-name" required>
                                Name
                            </Label>
                            <Input
                                id="plan-name"
                                value={form.data.name}
                                onChange={(e) => handleNameChange(e.target.value)}
                                placeholder="e.g. Growth"
                                required
                                invalid={Boolean(form.errors.name)}
                            />
                            {form.errors.name && <p className="text-xs text-destructive">{form.errors.name}</p>}
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="plan-slug" required>
                                Slug
                            </Label>
                            <Input
                                id="plan-slug"
                                value={form.data.slug}
                                onChange={(e) => {
                                    setSlugTouched(true);
                                    form.setData('slug', e.target.value);
                                }}
                                placeholder="e.g. growth"
                                className="font-mono"
                                required
                                invalid={Boolean(form.errors.slug)}
                            />
                            {form.errors.slug && <p className="text-xs text-destructive">{form.errors.slug}</p>}
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="plan-price" required>
                                Price (₦ / month)
                            </Label>
                            <Input
                                id="plan-price"
                                type="number"
                                min={0}
                                step={1}
                                value={form.data.price}
                                onChange={(e) => form.setData('price', e.target.value)}
                                invalid={Boolean(form.errors.price)}
                            />
                            <p className="text-xs text-muted-foreground">Enter 0 for a free tier.</p>
                            {form.errors.price && <p className="text-xs text-destructive">{form.errors.price}</p>}
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="plan-max-members">Max members</Label>
                            <Input
                                id="plan-max-members"
                                type="number"
                                min={1}
                                step={1}
                                value={form.data.max_members}
                                onChange={(e) => form.setData('max_members', e.target.value)}
                                placeholder="Leave blank for unlimited"
                                invalid={Boolean(form.errors.max_members)}
                            />
                            {form.errors.max_members && (
                                <p className="text-xs text-destructive">{form.errors.max_members}</p>
                            )}
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="plan-paystack-code">Paystack plan code</Label>
                            <Input
                                id="plan-paystack-code"
                                value={form.data.paystack_plan_code}
                                onChange={(e) => form.setData('paystack_plan_code', e.target.value)}
                                placeholder="PLN_xxxxxxxxxxxx"
                                className="font-mono"
                                invalid={Boolean(form.errors.paystack_plan_code)}
                            />
                            {form.errors.paystack_plan_code && (
                                <p className="text-xs text-destructive">{form.errors.paystack_plan_code}</p>
                            )}
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="plan-sort-order">Sort order</Label>
                            <Input
                                id="plan-sort-order"
                                type="number"
                                min={0}
                                step={1}
                                value={form.data.sort_order}
                                onChange={(e) => form.setData('sort_order', e.target.value)}
                                invalid={Boolean(form.errors.sort_order)}
                            />
                            {form.errors.sort_order && (
                                <p className="text-xs text-destructive">{form.errors.sort_order}</p>
                            )}
                        </div>

                        <div className="sm:col-span-2">
                            <Checkbox
                                id="plan-is-active"
                                checked={form.data.is_active}
                                onChange={(e) => form.setData('is_active', e.target.checked)}
                                label="Active plan"
                                description="Inactive plans are hidden from new subscriptions and plan override selectors."
                            />
                        </div>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                        <div className="space-y-1">
                            <CardTitle>Included Features</CardTitle>
                            <CardDescription>
                                {form.data.features.length} of {sortedFeatures.length} features selected.
                            </CardDescription>
                        </div>
                        <div className="flex items-center gap-2">
                            <Button type="button" variant="outline" size="sm" onClick={selectAllFeatures}>
                                Select all
                            </Button>
                            <Button type="button" variant="ghost" size="sm" onClick={clearAllFeatures}>
                                Clear all
                            </Button>
                        </div>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        {form.errors.features && (
                            <Alert variant="destructive">
                                <p>{form.errors.features}</p>
                            </Alert>
                        )}
                        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                            {sortedFeatures.map(([key, label]) => {
                                const checked = form.data.features.includes(key);
                                return (
                                    <div
                                        key={key}
                                        className={
                                            checked
                                                ? 'rounded-lg border border-primary/40 bg-accent/40 p-3 transition-colors'
                                                : 'rounded-lg border border-border bg-card p-3 transition-colors hover:bg-muted/40'
                                        }
                                    >
                                        <Checkbox
                                            id={`feature-${key}`}
                                            checked={checked}
                                            onChange={() => toggleFeature(key)}
                                            label={label}
                                            description={<span className="font-mono text-[11px]">{key}</span>}
                                        />
                                    </div>
                                );
                            })}
                        </div>
                    </CardContent>
                    <CardFooter className="justify-end">
                        <Link href={routes.platform.plans.index()} className={buttonClasses({ variant: 'outline' })}>
                            Cancel
                        </Link>
                        <Button type="submit" loading={form.processing}>
                            {isEditing ? 'Save changes' : 'Create plan'}
                        </Button>
                    </CardFooter>
                </Card>
            </form>
        </PlatformLayout>
    );
}
