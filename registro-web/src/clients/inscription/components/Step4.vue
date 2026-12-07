<template>
  <v-form ref="form">
    <v-card class="my-2 border-primary border-lg" title="Message">
      <v-card-text>
        <v-textarea
          variant="outlined"
          v-model="message"
          label="Une question, un souhait ... ?"
          rows="3"
        ></v-textarea>
      </v-card-text>
    </v-card>

    <v-card
      class="my-2 border-primary border-lg"
      title="Fonds de soutien"
      v-if="settings.ShowFondSoutien"
    >
      <v-card-text>
        <v-checkbox
          density="compact"
          color="primary"
          v-model="fondSoutien"
          label="Je souhaite être contacté par le fonds de soutien pour éviter que le prix du séjour ne soit un obstacle à l'inscription."
          :hint="
            fondSoutien ? `Une réponse vous sera donnée sous 10 jours.` : ''
          "
        >
        </v-checkbox>
      </v-card-text>
    </v-card>

    <v-card
      class="mt-1 mb-3 border-primary border-lg"
      title="Contacts additionnels"
      :subtitle="
        smAndUp
          ? `Adresses mails mises en copies des courriels concernant votre inscription.`
          : `Adresses en copies des courriels.`
      "
    >
      <v-card-text>
        <StringList
          label="Mails"
          v-model="mails"
          :rule="FormRules.validMails()"
        ></StringList>
      </v-card-text>
    </v-card>

    <v-card
      class="my-2 border-primary border-lg"
      title="Responsabilité civile"
      v-if="props.settings.RequireResponsabiliteCivile"
    >
      <v-card-text>
        <v-checkbox
          density="comfortable"
          class="mb-2"
          v-model="hasResponsabiliteCivile"
          color="primary"
          :rules="[FormRules.required('Merci de contracter une assurance.')]"
        >
          <template #label>
            Une assurance responsabilité civile est obligatoire. J'atteste que
            les participants sont bien couverts par une responsabilité civile.
          </template>
        </v-checkbox>
      </v-card-text>
    </v-card>

    <v-card class="my-2 border-primary border-lg" title="Autorisations">
      <v-card-text>
        <v-checkbox
          density="comfortable"
          class="mb-2"
          v-model="autorisationVehicules"
          color="primary"
          v-if="props.settings.ShowAutorisationVehicules"
          :rules="[FormRules.required('Merci de donner votre autorisation')]"
        >
          <template #label>
            Pour chaque participant dont j'ai la responsabilité, j'autorise le
            transport dans les véhicules de l'association.
          </template>
        </v-checkbox>

        <v-checkbox
          density="comfortable"
          class="mb-2"
          v-model="autorisationSoin"
          color="primary"
          :rules="[FormRules.required('Merci de donner votre autorisation')]"
        >
          <template #label>
            En cas de nécessité , j'autorise l'appel aux soins légaux de
            médecine et de chirurgie et je m'engage à rembourser les frais
            avancés.
          </template>
        </v-checkbox>

        <v-checkbox v-model="partageAdresse" color="primary">
          <template #label>
            <div>
              J’autorise la diffusion de mes <b>coordonnées</b> (nom, adresse
              mail et commune) auprès des familles inscrites à ce séjour afin de
              faciliter l’organisation d’éventuels covoiturages.
            </div>
          </template>
        </v-checkbox>

        <v-alert type="info" class="my-2 mb-4">
          Dans le cadre des activités de l'association, des photographies ou des
          séquences vidéo pourront être faites.
          <br />
          En vous inscrivant, vous autorisez la diffusion <i>restreinte</i> de
          ces souvenirs, sur une plateforme protégée, le site internet ou les
          brochures papier. <br /><br />
          Sur votre demande, nous nous engageons à retirer dans les plus brefs
          délais toute photo ou vidéo que nous aurions publiée. Pour cela, vous
          pouvez le spécifier en envoyant un mail à
          <a :href="hrefRetraitMedia">{{ props.settings.EmailRetraitPhotos }}</a
          >.
        </v-alert>
      </v-card-text>
    </v-card>

    <v-card
      title="Charte"
      class="my-2 border-primary border-lg"
      v-if="props.settings.ShowCharteConduite"
    >
      <v-card-text style="line-height: 2em">
        Je m’engage à respecter la foi en Jésus-Christ. <br />
        Je m’engage à avoir une attitude constructive dans le séjour :
        <ul class="px-4">
          <li>en coopérant avec les encadrants et dans l’équipe</li>
          <li>en participant activement aux activités organisées</li>
          <li>en cherchant des solutions en cas de problèmes</li>
          <li>
            en respectant les limites fixées : relations non-équivoques
            (sexuellement), non-violentes
          </li>
          <li>
            en vivant un temps « bonne santé » : renoncer à la consommation
            d’alcool, de cigarettes, de drogues, d’internet, de réseaux
            sociaux....
          </li>
        </ul>

        <v-checkbox
          density="compact"
          color="primary"
          label="J'accepte la charte"
          v-model="isCharteOK"
          :rules="[FormRules.required(`Merci d'accepter la charte.`)]"
        ></v-checkbox>
      </v-card-text>
    </v-card>
  </v-form>
</template>

<script lang="ts" setup>
import { computed, useTemplateRef } from "vue";
import type { ConfigInscription } from "../logic/api";
import { FormRules } from "@/utils";
import { useDisplay } from "vuetify";

const props = defineProps<{
  settings: ConfigInscription;
}>();

const { smAndUp } = useDisplay();

const partageAdresse = defineModel<boolean>("partageAdresse", {
  required: true,
});
const fondSoutien = defineModel<boolean>("fondSoutien", {
  required: true,
});
const mails = defineModel<string[] | null>("mails", {
  required: true,
});
const message = defineModel<string>("message", {
  required: true,
});

const isCharteOK = defineModel<boolean>("charte", {
  required: true,
});

const hrefRetraitMedia = computed(
  () => `mailto:${props.settings.EmailRetraitPhotos}`,
);

const autorisationVehicules = defineModel<boolean>("autorisationVehicules", {
  required: true,
});
const autorisationSoin = defineModel<boolean>("autorisationSoin", {
  required: true,
});
const hasResponsabiliteCivile = defineModel<boolean>(
  "hasResponsabiliteCivile",
  {
    required: true,
  },
);

const form = useTemplateRef("form");

defineExpose({
  async validate() {
    const result = await form.value?.validate();
    return result?.valid ?? true;
  },
});
</script>
