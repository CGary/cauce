package com.cauce.feature.revisionsemanal

import androidx.navigation.NavController
import androidx.navigation.NavGraphBuilder
import com.cauce.core.events.FeatureModule
import com.cauce.core.events.projection.Projection

/** Projections only (SPEC section 5): no screen, no route, no device effect in v1. */
class RevisionSemanalFeatureModule : FeatureModule {
    override val id: String = "revision_semanal"

    override val eventTypes: Set<String> = setOf(
        "revision_semanal_registrada",
        "alarma_creada",
        "alarma_modificada",
        "alarma_disparada",
        "alarma_atendida",
        "reunion_sincronizada",
        "reunion_eliminada_en_origen",
    )

    override val projections: List<Projection<*>> = listOf(ResumenSemana, Revisiones)

    // The interface forces this member; it registers nothing.
    override fun NavGraphBuilder.navGraph(nav: NavController) {}
}
