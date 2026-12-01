"""Crucible's sampler and scheduler names (stable-diffusion.cpp's) in
ComfyUI's vocabulary. ComfyUI's own names pass through unchanged."""

SAMPLERS = {
    "euler": "euler",
    "euler_a": "euler_ancestral",
    "euler_cfg_pp": "euler_cfg_pp",
    "euler_a_cfg_pp": "euler_ancestral_cfg_pp",
    "euler_ge": "gradient_estimation",
    "heun": "heun",
    "dpm2": "dpm_2",
    "dpm++2s_a": "dpmpp_2s_ancestral",
    "dpm++2m": "dpmpp_2m",
    "dpm++2mv2": "dpmpp_2m",
    "dpm++2m_sde": "dpmpp_2m_sde_gpu",
    "dpm++2m_sde_bt": "dpmpp_2m_sde",
    "er_sde": "er_sde",
    "res_multistep": "res_multistep",
    # RES 2s is a two-stage exponential integrator; ComfyUI's closest is
    # SEEDS-2.
    "res_2s": "seeds_2",
    "ipndm": "ipndm",
    "ipndm_v": "ipndm_v",
    "lms": "lms",
    "lcm": "lcm",
    "ddim_trailing": "ddim",
    "tcd": "lcm",
}

SCHEDULERS = {
    "discrete": "normal",
    "default": "simple",
    "karras": "karras",
    "exponential": "exponential",
    "sgm_uniform": "sgm_uniform",
    "simple": "simple",
    "kl_optimal": "kl_optimal",
    "beta": "beta",
    "lcm": "sgm_uniform",
    # Flow schedules: ComfyUI's simple schedule already applies the
    # model's shift.
    "flux": "simple",
    "flux2": "simple",
    "logit_normal": "simple",
    # MiniMax-H3-Image: ComfyUI maps the stock schedule at 6 steps onto the
    # distilled sigma grid itself.
    "minimax-h3-image": "simple",
}


def _pick(name, table, known, fallback):
    """Returns ComfyUI's name and, when it isn't the one asked for, a note."""
    asked = name or fallback
    got = table.get(asked, asked)
    if got not in known:
        return fallback, "%s isn't in ComfyUI; using %s" % (asked, fallback)
    return got, ""


def sampler(name, known):
    return _pick(name, SAMPLERS, known, "euler")


def scheduler(name, known):
    return _pick(name, SCHEDULERS, known, "simple")
