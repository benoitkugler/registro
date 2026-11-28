<template>
  <v-card subtitle="Configuration">
    <template v-slot:append>
      <v-text-field
        variant="outlined"
        density="compact"
        label="Année"
        v-model.number="inner.Year"
        type="number"
        width="150"
        :readonly="props.readonly"
      ></v-text-field>
    </template>
    <v-card-text>
      <v-row>
        <v-col align-self="center" cols="2">
          <v-card-subtitle class="pa-0 ma-0">
            Prix d'un repas <br />
            <small> (pour 1 personne)</small>
          </v-card-subtitle>
        </v-col>
        <v-col align-self="center">
          <MontantField
            :model-value="montant(inner.MealsCost[0])"
            @update:model-value="(v) => (inner.MealsCost[0] = v.Cent)"
            readonly-currency
            label="Petit déjeuner"
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
        <v-col align-self="center">
          <MontantField
            :model-value="montant(inner.MealsCost[1])"
            @update:model-value="(v) => (inner.MealsCost[1] = v.Cent)"
            readonly-currency
            label="Midi"
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
        <v-col align-self="center">
          <MontantField
            :model-value="montant(inner.MealsCost[2])"
            @update:model-value="(v) => (inner.MealsCost[2] = v.Cent)"
            readonly-currency
            label="Goûter"
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
        <v-col align-self="center">
          <MontantField
            :model-value="montant(inner.MealsCost[3])"
            @update:model-value="(v) => (inner.MealsCost[3] = v.Cent)"
            readonly-currency
            label="Soir"
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
        <v-col align-self="center">
          <MontantField
            :model-value="montant(inner.MealsCost[4])"
            @update:model-value="(v) => (inner.MealsCost[4] = v.Cent)"
            readonly-currency
            label="Cinquième"
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
      </v-row>
      <v-row>
        <v-col>
          <v-text-field
            variant="underlined"
            density="compact"
            type="number"
            min="0"
            v-model.number="inner.SmallMealThreshold"
            label="Seuil 'Petit camp'"
            hint="Applique une majoration si le nombre d'inscrits est strictement inférieur à ce seuil."
            persistent-hint
            :readonly="props.readonly"
          >
          </v-text-field>
        </v-col>
        <v-col>
          <v-text-field
            variant="underlined"
            density="compact"
            type="number"
            min="0"
            v-model.number="inner.SmallMealMajoration"
            suffix="%"
            label="Majoration 'Petit camp'"
            hint="Pourcentage ajouté au coût des repas, pour un petit camp."
            persistent-hint
            :readonly="props.readonly"
          >
          </v-text-field>
        </v-col>
      </v-row>

      <v-row v-if="showFraisACVE">
        <v-col>
          <MontantField
            :model-value="montant(inner.ChauffageMDR)"
            @update:model-value="(v) => (inner.ChauffageMDR = v.Cent)"
            readonly-currency
            label="Chauffage MdR"
            hint="Coût du chauffage pour une journée (actif de Novembre à Avril)"
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
        <v-col>
          <MontantField
            :model-value="montant(inner.EntretienMDR)"
            @update:model-value="(v) => (inner.EntretienMDR = v.Cent)"
            readonly-currency
            label="Entretien MdR"
            hint="Frais d'entretien pour une journée et un participant"
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
        <v-col>
          <MontantField
            :model-value="montant(inner.MaterielMDR)"
            @update:model-value="(v) => (inner.MaterielMDR = v.Cent)"
            readonly-currency
            label="Matériel MdR"
            hint="Coût du matériel pour une journée et un participant"
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
      </v-row>
      <v-row v-if="showFraisACVE">
        <v-col>
          <MontantField
            :model-value="montant(inner.AssoCars[0])"
            @update:model-value="(v) => (inner.AssoCars[0] = v.Cent)"
            readonly-currency
            label="Frais Bus"
            hint="Coût d'utilisation, au kilomètre, du bus de l'association."
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
        <v-col>
          <MontantField
            :model-value="montant(inner.AssoCars[1])"
            @update:model-value="(v) => (inner.AssoCars[1] = v.Cent)"
            readonly-currency
            label="Frais Minibus"
            hint="Coût d'utilisation, au kilomètre, d'un minibus de l'association."
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
        <v-col>
          <MontantField
            :model-value="montant(inner.AssoCars[2])"
            @update:model-value="(v) => (inner.AssoCars[2] = v.Cent)"
            readonly-currency
            label="Frais Véhicule léger"
            hint="Coût d'utilisation, au kilomètre, d'un véhicule léger de l'association."
            :readonly="props.readonly"
          ></MontantField>
        </v-col>
      </v-row>
    </v-card-text>
    <v-card-actions v-if="!props.readonly">
      <v-spacer></v-spacer>
      <v-btn color="green" @click="emit('update', inner)"> Enregistrer </v-btn>
    </v-card-actions>
  </v-card>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from "vue";
import { type Montant } from "@/clients/backoffice/logic/api";
import MontantField from "@/components/MontantField.vue";
import type { ComptaConfigOut, Int } from "../../logic/api";
import { showFraisACVE } from "../../logic/logic.ts";
import { copy } from "@/utils";

const props = defineProps<{
  config: ComptaConfigOut;
  readonly?: boolean;
}>();

const emit = defineEmits<{
  (e: "update", cfg: ComptaConfigOut): void;
}>();

const backofficeCurrency = computed(() => props.config.Currency);

function montant(cents: Int): Montant {
  return { Cent: cents, Currency: backofficeCurrency.value };
}

const inner = ref(copy(props.config));

watch(
  () => props.config,
  (config) => (inner.value = copy(config)),
);
</script>
