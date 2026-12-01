<script setup lang="ts">
import InputError from '@/components/InputError.vue';
import TextLink from '@/components/TextLink.vue';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import AuthBase from '@/layouts/AuthLayout.vue';
import { login } from '@/routes';
import { store } from '@/routes/register';
import { Form, Head } from '@inertiajs/vue3';

interface Props {
    invitation?: {
        token: string;
        email: string | null;
        delivery_method: 'email' | 'whatsapp';
        whatsapp_phone: string | null;
        family_name: string;
        role_label: string;
    };
}

const props = withDefaults(defineProps<Props>(), {
    invitation: () => ({
        token: '',
        email: null,
        delivery_method: 'email',
        whatsapp_phone: null,
        family_name: '',
        role_label: '',
    }),
});
</script>

<template>
    <AuthBase
        title="Join a Family"
        :description="`You've been invited to join ${props.invitation.family_name} as ${props.invitation.role_label}.`"
    >
        <Head :title="`Join ${props.invitation.family_name}`" />

        <Form
            v-bind="store.form()"
            :reset-on-success="['password', 'password_confirmation']"
            v-slot="{ errors, processing }"
            class="flex flex-col gap-6"
        >
            <input
                type="hidden"
                name="invitation_token"
                :value="props.invitation.token"
            />

            <p class="text-sm text-muted-foreground">
                Create your own password to join the family.
            </p>
            <InputError :message="errors.invitation" />
            <div class="grid gap-6">
                <div class="grid gap-2">
                    <Label for="name">Name</Label>
                    <Input
                        id="name"
                        type="text"
                        required
                        autofocus
                        :tabindex="1"
                        autocomplete="name"
                        name="name"
                        placeholder="Full name"
                    />
                    <InputError :message="errors.name" />
                </div>

                <div class="grid gap-2">
                    <Label for="email">Email address</Label>
                    <Input
                        id="email"
                        type="email"
                        required
                        :tabindex="2"
                        autocomplete="email"
                        name="email"
                        :default-value="props.invitation.email ?? ''"
                        :readonly="!!props.invitation.email"
                        placeholder="email@example.com"
                    />
                    <InputError :message="errors.email" />
                </div>

                <div class="grid gap-2">
                    <Label for="password">Password</Label>
                    <Input
                        id="password"
                        type="password"
                        required
                        :tabindex="3"
                        autocomplete="new-password"
                        name="password"
                        placeholder="Password"
                    />
                    <InputError :message="errors.password" />
                </div>

                <div class="grid gap-2">
                    <Label for="password_confirmation">Confirm password</Label>
                    <Input
                        id="password_confirmation"
                        type="password"
                        required
                        :tabindex="4"
                        autocomplete="new-password"
                        name="password_confirmation"
                        placeholder="Confirm password"
                    />
                    <InputError :message="errors.password_confirmation" />
                </div>

                <Button
                    type="submit"
                    class="mt-2 w-full"
                    tabindex="5"
                    :disabled="processing"
                >
                    <Spinner v-if="processing" />
                    Join {{ props.invitation.family_name }}
                </Button>
            </div>

            <div class="text-center text-sm text-muted-foreground">
                Already have an account?
                <TextLink
                    :href="login()"
                    class="underline underline-offset-4"
                    :tabindex="6"
                    >Sign in to join</TextLink
                >
            </div>
        </Form>
    </AuthBase>
</template>
